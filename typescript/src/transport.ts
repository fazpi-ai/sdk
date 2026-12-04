import { randomUUID } from 'node:crypto';
import { APIError, AbortError, ProtocolError, TimeoutError, TransportError } from './errors.js';

export interface ClientOptions {
  apiKey: string;
  baseURL: string;
  fetch?: typeof globalThis.fetch;
  timeoutMs?: number;
  maxRetries?: number;
  maxResponseBytes?: number;
  allowInsecureHTTP?: boolean;
}
export interface RequestOptions {
  signal?: AbortSignal;
  timeoutMs?: number;
  maxRetries?: number;
  /** Persist this key when retrying an operation from another process. */
  idempotencyKey?: string;
}
function integer(value: number, min: number, max: number, name: string): number {
  if (!Number.isSafeInteger(value) || value < min || value > max) throw new TypeError(`Invalid ${name}.`);
  return value;
}
export function resourceID(id: string): string {
  if (typeof id !== 'string' || !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(id)) throw new TypeError('Invalid resource ID.');
  return id;
}
export function operationKey(value?: string): string {
  const key = value ?? randomUUID();
  if (!/^[\x21-\x7e]{1,128}$/.test(key)) throw new TypeError('Invalid idempotency key.');
  return key;
}
function abortScope(signal: AbortSignal | undefined, timeoutMs: number) {
  const controller = new AbortController();
  let timedOut = false;
  const timer = setTimeout(() => { timedOut = true; controller.abort(); }, timeoutMs);
  const cancel = () => { clearTimeout(timer); controller.abort(); };
  if (signal?.aborted) cancel(); else signal?.addEventListener('abort', cancel, { once: true });
  return { signal: controller.signal, timedOut: () => timedOut, close: () => { clearTimeout(timer); signal?.removeEventListener('abort', cancel); } };
}
function wait(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) { reject(new AbortError('Request aborted.')); return; }
    const abort = () => { clearTimeout(timer); reject(new AbortError('Request aborted.')); };
    const timer = setTimeout(() => { signal.removeEventListener('abort', abort); resolve(); }, ms);
    signal.addEventListener('abort', abort, { once: true });
  });
}
async function readLimited(response: Response, limit: number): Promise<string> {
  if (!response.body) return '';
  const reader = response.body.getReader();
  const decoder = new TextDecoder('utf-8', { fatal: true });
  let bytes = 0; let result = '';
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      bytes += value.byteLength;
      if (bytes > limit) { await reader.cancel(); throw new ProtocolError('Response exceeds maxResponseBytes; reduce the page size or raise the configured limit.'); }
      try { result += decoder.decode(value, { stream: true }); } catch { throw new ProtocolError('Invalid UTF-8 response.'); }
    }
    try { return result + decoder.decode(); } catch { throw new ProtocolError('Invalid UTF-8 response.'); }
  } catch (error) {
    if (error instanceof ProtocolError) throw error;
    throw error;
  } finally { reader.releaseLock(); }
}
function retryAfter(value: string | null): number | undefined {
  if (value === null) return undefined;
  const seconds = Number(value);
  if (value.trim() !== '' && Number.isFinite(seconds) && seconds >= 0) return Math.min(30_000, seconds * 1000);
  const timestamp = Date.parse(value);
  return Number.isFinite(timestamp) ? Math.min(30_000, Math.max(0, timestamp - Date.now())) : undefined;
}
export interface OpenedStream { response: Response; close: () => void }
export class Transport {
  readonly baseURL: URL;
  readonly timeoutMs: number;
  readonly maxRetries: number;
  readonly maxResponseBytes: number;
  private readonly credential: string;
  private readonly fetcher: typeof globalThis.fetch;
  constructor(options: ClientOptions) {
    if (typeof process === 'undefined' || !process.versions?.node) throw new TypeError('Fazpi SDK supports backend Node.js only.');
    if (!options || typeof options.apiKey !== 'string' || !/^fz_sk_[0-9a-f]{64}$/.test(options.apiKey)) throw new TypeError('A valid server API key is required.');
    let base: URL;
    try { base = new URL(options.baseURL); } catch { throw new TypeError('A valid baseURL is required.'); }
    if (!['http:', 'https:'].includes(base.protocol) || base.username || base.password || base.search || base.hash) throw new TypeError('baseURL must be an HTTP(S) URL without credentials, query or fragment.');
    const loopback = ['localhost', '127.0.0.1', '[::1]'].includes(base.hostname);
    if (base.protocol === 'http:' && !loopback && !options.allowInsecureHTTP) throw new TypeError('Use HTTPS, or explicitly enable allowInsecureHTTP for a trusted development server.');
    base.pathname = base.pathname.replace(/\/+$/, '');
    this.baseURL = base;
    this.credential = options.apiKey;
    this.fetcher = options.fetch ?? globalThis.fetch.bind(globalThis);
    this.timeoutMs = integer(options.timeoutMs ?? 30_000, 1, 3_600_000, 'timeoutMs');
    this.maxRetries = integer(options.maxRetries ?? 2, 0, 5, 'maxRetries');
    this.maxResponseBytes = integer(options.maxResponseBytes ?? 8 * 1024 * 1024, 1, 64 * 1024 * 1024, 'maxResponseBytes');
  }
  async request<T>(method: string, path: string, body: unknown, options: RequestOptions = {}, safe = method === 'GET', query?: URLSearchParams, stream = false, binary = false): Promise<T> {
    const timeout = integer(options.timeoutMs ?? this.timeoutMs, 1, 3_600_000, 'timeoutMs');
    const retries = integer(options.maxRetries ?? this.maxRetries, 0, 5, 'maxRetries');
    const url = new URL(this.baseURL); url.pathname = this.baseURL.pathname + path;
    if (query) url.search = query.toString();
    const scope = abortScope(options.signal, timeout);
    let handedOff = false;
    const deadline = Date.now() + timeout;
    const key = options.idempotencyKey;
    const serialized = body === undefined ? undefined : JSON.stringify(body);
    const retryable = safe || key !== undefined;
    try {
      for (let attempt = 0; ; attempt++) {
        if (scope.signal.aborted) throw options.signal?.aborted ? new AbortError('Request aborted.') : new TimeoutError('Request timed out.');
        try {
          const response = await this.fetcher(url, { method, redirect: 'manual', signal: scope.signal, headers: {
            Authorization: `Bearer ${this.credential}`, Accept: stream ? 'text/event-stream' : binary ? 'application/octet-stream' : 'application/json', 'X-Fazpi-SDK': 'typescript/0.3.0',
            ...(serialized === undefined ? {} : { 'Content-Type': 'application/json' }),
            ...(key === undefined ? {} : { 'Idempotency-Key': key }),
          }, ...(serialized === undefined ? {} : { body: serialized }) });
          if (stream && response.ok) {
            if (!response.headers.get('content-type')?.toLowerCase().startsWith('text/event-stream')) {
              await response.body?.cancel();
              throw new ProtocolError('Expected text/event-stream response.');
            }
            handedOff = true;
            return { response, close: scope.close } as T;
          }
          if(binary && response.ok) return await readBinary(response,20*1024*1024) as T;
          const text = await readLimited(response, this.maxResponseBytes);
          let value: any;
          try { value = JSON.parse(text); } catch { if (response.ok) throw new ProtocolError('API returned invalid JSON.'); }
          if (!response.ok) {
            const detail = value?.error;
            const code = typeof detail?.code === 'string' ? detail.code : 'http_error';
            const message = typeof detail?.message === 'string' ? detail.message : `Fazpi API returned HTTP ${response.status}.`;
            const id = response.headers.get('x-request-id') ?? (typeof detail?.request_id === 'string' ? detail.request_id : '');
            throw new APIError(response.status, code, message, id, retryAfter(response.headers.get('retry-after')));
          }
          return value as T;
        } catch (error) {
          if (scope.signal.aborted) throw options.signal?.aborted ? new AbortError('Request aborted.') : new TimeoutError('Request timed out.');
          if (error instanceof ProtocolError || error instanceof AbortError || error instanceof TimeoutError) throw error;
          const failure = error instanceof APIError ? error : new TransportError('Network request failed.', { cause: error });
          const transient = failure instanceof TransportError || (failure instanceof APIError && [408, 429, 500, 502, 503, 504].includes(failure.status));
          if (!retryable || !transient || attempt >= retries) throw failure;
          const delay = failure instanceof APIError && failure.retryAfterMs !== undefined ? failure.retryAfterMs : Math.min(2000, 200 * 2 ** attempt);
          if (Date.now() + delay >= deadline) throw failure;
          try { await wait(delay, scope.signal); } catch { throw scope.timedOut() ? new TimeoutError('Request timed out.') : new AbortError('Request aborted.'); }
        }
      }
    } finally { if (!handedOff) scope.close(); }
  }
}

async function readBinary(response:Response,limit:number):Promise<Uint8Array>{
 if(!response.body)return new Uint8Array();
 const reader=response.body.getReader();const chunks:Uint8Array[]=[];let total=0;
 try{for(;;){const {done,value}=await reader.read();if(done)break;total+=value.byteLength;if(total>limit){await reader.cancel();throw new ProtocolError('Download exceeds 20 MiB.');}chunks.push(value);}}
 finally{reader.releaseLock();}
 const result=new Uint8Array(total);let offset=0;for(const chunk of chunks){result.set(chunk,offset);offset+=chunk.byteLength;}return result;
}
