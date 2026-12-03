import { APIError, AbortError, ProtocolError, TransportError } from './errors.js';
import { resourceID, type RequestOptions, type OpenedStream, type Transport } from './transport.js';
import type { PublicEvent } from './types.js';
export interface StreamOptions extends RequestOptions {
  /** Last fully processed event ID, persisted as a string. */
  after?: string;
  /** Bounded automatic reconnections; never resends the user message. Default 2. */
  maxReconnects?: number;
}
function cursor(value: string): bigint {
  if (!/^[0-9]+$/.test(value) || value.length > 19 || BigInt(value) > 9223372036854775807n) throw new ProtocolError('Invalid stream cursor.');
  return BigInt(value);
}
/** Incremental SSE framing, bounded even when a peer omits frame/line separators. */
export async function* parseEvents(body: ReadableStream<Uint8Array>): AsyncGenerator<PublicEvent> {
  const reader = body.getReader();
  const decoder = new TextDecoder('utf-8', { fatal: true });
  const maxFrame = 1024 * 1024;
  let pending = ''; let data: string[] = []; let id = ''; let event = ''; let size = 0; let skipLF = false;
  function line(value: string): PublicEvent | undefined {
    size += Buffer.byteLength(value, 'utf8') + 1;
    if (size > maxFrame) throw new ProtocolError('SSE frame exceeds 1 MiB.');
    if (value === '') {
      let parsed: PublicEvent | undefined;
      if (data.length) {
        try { parsed = JSON.parse(data.join('\n')); } catch { throw new ProtocolError('Invalid SSE JSON.'); }
        if (!parsed || typeof parsed !== 'object' || typeof parsed.id !== 'string' || !id || parsed.id !== id || parsed.type !== event || typeof parsed.run_id !== 'string' || typeof parsed.conversation_id !== 'string') throw new ProtocolError('Invalid SSE event envelope.');
        cursor(id);
      }
      data = []; id = ''; event = ''; size = 0;
      return parsed;
    }
    if (value.startsWith(':')) return;
    const colon = value.indexOf(':');
    const field = colon < 0 ? value : value.slice(0, colon);
    let content = colon < 0 ? '' : value.slice(colon + 1);
    if (content.startsWith(' ')) content = content.slice(1);
    if (field === 'data') data.push(content);
    else if (field === 'id') id = content;
    else if (field === 'event') event = content;
    return;
  }
  try {
    for (;;) {
      const { value, done } = await reader.read();
      let decoded: string;
      try { decoded = done ? decoder.decode() : decoder.decode(value, { stream: true }); } catch { throw new ProtocolError('Invalid UTF-8 stream.'); }
      for (const char of decoded) {
        if (skipLF) { skipLF = false; if (char === '\n') continue; }
        if (char === '\r' || char === '\n') {
          const result = line(pending); pending = ''; skipLF = char === '\r';
          if (result) yield result;
        } else {
          pending += char;
          if (pending.length > maxFrame) throw new ProtocolError('SSE line exceeds 1 MiB.');
        }
      }
      if (done) return; // An incomplete final frame is deliberately not delivered/acknowledged.
    }
  } finally { await reader.cancel().catch(() => {}); reader.releaseLock(); }
}
export async function* streamRun(transport: Transport, runID: string, options: StreamOptions = {}): AsyncGenerator<PublicEvent> {
  resourceID(runID);
  let after = options.after ?? '0'; cursor(after);
  const reconnects = options.maxReconnects ?? 2;
  if (!Number.isSafeInteger(reconnects) || reconnects < 0 || reconnects > 5) throw new TypeError('Invalid maxReconnects.');
  for (let attempt = 0; ; attempt++) {
    let opened: OpenedStream | undefined;
    try {
      opened = await transport.request<OpenedStream>('GET', `/runs/${runID}/events`, undefined, options, true, new URLSearchParams({ after }), true);
      if (!opened.response.body) throw new ProtocolError('Missing SSE response body.');
      for await (const value of parseEvents(opened.response.body)) {
        if (value.run_id !== runID) throw new ProtocolError('Stream returned another run.');
        if (cursor(value.id) <= cursor(after)) continue;
        after = value.id;
        yield value;
        if ((value.type === 'run.status' || value.type === 'run.error') && value.run && ['completed', 'failed', 'cancelled'].includes(value.run.status)) return;
      }
    } catch (error) {
      if (options.signal?.aborted) throw new AbortError('Stream aborted.');
      if (error instanceof ProtocolError || error instanceof APIError || attempt >= reconnects) throw error;
    } finally { opened?.close(); await opened?.response.body?.cancel().catch(() => {}); }
    if (attempt >= reconnects) throw new TransportError('Stream ended before a terminal run status; resume using the last processed event ID.');
  }
}
