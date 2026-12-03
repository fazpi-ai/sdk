export class FazpiError extends Error {
  constructor(message: string, options?: ErrorOptions) {
    super(message, options);
    this.name = new.target.name;
  }
}
export class APIError extends FazpiError {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestID: string,
    readonly retryAfterMs?: number,
  ) { super(message); }
}
export class TransportError extends FazpiError {}
export class ProtocolError extends FazpiError {}
export class TimeoutError extends FazpiError {}
export class AbortError extends FazpiError {}
