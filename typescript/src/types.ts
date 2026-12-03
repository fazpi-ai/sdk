/** Public inference types. No private account or runtime objects cross this API. */
export type Target = { type: 'agent' | 'group'; id: string };
export interface Agent { id: string; name: string }
export interface Conversation { id: string; target: Target; created_at: string }
export interface Message {
  incomplete?: boolean;
  id: string;
  conversation_id: string;
  role: 'user' | 'assistant';
  text: string;
  agent: Agent | null;
  created_at: string;
}
export type RunStatus = 'queued' | 'running' | 'cancelling' | 'completed' | 'failed' | 'cancelled';
export interface APIErrorBody { code: string; message: string; request_id: string }
export interface Run {
  id: string;
  conversation_id: string;
  status: RunStatus;
  created_at: string;
  error: APIErrorBody | null;
}
export interface MessagePage { data: Message[]; next_cursor: string | null }
export interface CreateConversation { subject_id: string; target: Target }
export interface CreateMessage { text: string }
/** Keep persisted cursor IDs as strings; JavaScript numbers can lose precision. */
export interface PublicEvent {
  id: string;
  type: 'text.delta' | 'message.completed' | 'run.status' | 'run.error' | 'activity' | 'message.partial';
  conversation_id: string;
  run_id: string;
  agent?: Agent | null;
  delta?: string;
  message?: Message;
  run?: Run;
  activity?: Activity;
}

export interface Activity {
  kind: 'thinking' | 'tool' | 'compaction' | 'agent';
  phase: 'started' | 'completed' | 'failed' | 'skipped';
  label: string;
  tool_name?: string;
  call_id?: string;
}
