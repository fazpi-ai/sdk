import { streamRun, type StreamOptions } from './stream.js';
import type { Conversation, CreateConversation, CreateMessage, MessagePage, Run } from './types.js';
import { Transport, operationKey, resourceID, type ClientOptions, type RequestOptions } from './transport.js';

export interface MessageListParams { after?: string; limit?: number }
class Messages {
  constructor(private readonly transport: Transport) {}
  create(conversationID: string, body: CreateMessage, options: RequestOptions = {}): Promise<Run> {
    return this.transport.request('POST', `/conversations/${resourceID(conversationID)}/messages`, body, { ...options, idempotencyKey: operationKey(options.idempotencyKey) });
  }
  list(conversationID: string, params: MessageListParams = {}, options?: RequestOptions): Promise<MessagePage> {
    const query = new URLSearchParams();
    if (params.after !== undefined) query.set('after', params.after);
    if (params.limit !== undefined) query.set('limit', String(params.limit));
    // Transport appends paths to preserve deployment prefixes such as /v2.
    const path = `/conversations/${resourceID(conversationID)}/messages`;
    return this.transport.request('GET', path, undefined, options, true, query);
  }
}
class Files {
 constructor(private readonly transport:Transport){}
 /** Download a published output file as bounded bytes; credentials stay on the backend. */
 download(conversationID:string,fileID:string,options?:RequestOptions):Promise<Uint8Array>{
  return this.transport.request('GET',`/conversations/${resourceID(conversationID)}/files/${resourceID(fileID)}`,undefined,options,true,undefined,false,true);
 }
}
class Conversations {
 readonly files:Files;
  readonly messages: Messages;
  constructor(private readonly transport: Transport) { this.messages = new Messages(transport); this.files=new Files(transport); }
  create(body: CreateConversation, options: RequestOptions = {}): Promise<Conversation> {
    return this.transport.request('POST', '/conversations', body, { ...options, idempotencyKey: operationKey(options.idempotencyKey) });
  }
  retrieve(id: string, options?: RequestOptions): Promise<Conversation> {
    return this.transport.request('GET', `/conversations/${resourceID(id)}`, undefined, options);
  }
}
class Runs {
  stream(id: string, options?: StreamOptions) { return streamRun(this.transport, id, options); }
  constructor(private readonly transport: Transport) {}
  retrieve(id: string, options?: RequestOptions): Promise<Run> { return this.transport.request('GET', `/runs/${resourceID(id)}`, undefined, options); }
  cancel(id: string, options?: RequestOptions): Promise<Run> { return this.transport.request('POST', `/runs/${resourceID(id)}/cancel`, undefined, options, true); }
}
export class Fazpi {
  readonly conversations: Conversations;
  readonly runs: Runs;
  constructor(options: ClientOptions) {
    const transport = new Transport(options);
    this.conversations = new Conversations(transport);
    this.runs = new Runs(transport);
  }
}
export default Fazpi;
