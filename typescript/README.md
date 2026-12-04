# @fazpi-ai/sdk

TypeScript and JavaScript client for Node.js 20+. Version 0.2.0. No browser SDK or UI.

```js
import { Fazpi } from '@fazpi-ai/sdk';
const client = new Fazpi({ apiKey: process.env.FAZPI_API_KEY, baseURL: process.env.FAZPI_BASE_URL });
const conversation = await client.conversations.create({ subject_id: trustedUserID, target: { type: 'agent', id: agentID } });
const run = await client.conversations.messages.create(conversation.id, { text: 'Hello' }, { idempotencyKey: durableOperationID });
for await (const event of client.runs.stream(run.id)) {
  await handlePublicEvent(event);
  // Persist event.id after processing. Keep it as a string.
}
```

Install with `npm install @fazpi-ai/sdk@0.2.0` or `pnpm add @fazpi-ai/sdk@0.2.0`. For the deployed API, use base URL `https://api.fazpi.ai/v2/api/v1`. Applications import the package by name; source-checkout examples use the local build.

Persist `conversation.id` and retrieve it in another process to continue without resending history. Both Go and Node clients use the same conversation IDs. For a group, use target type `group`.

Events include visible text, messages, agent attribution, thinking/tool/compaction activity and run states. Tools execute within Fazpi. Private reasoning, tool arguments/results, prompts and secrets are not part of the public event contract. No remote browser controls are exposed.

Use `runs.stream(runID, {after: lastProcessedEventID})` to resume observation. Closing the iterator or aborting its signal does not cancel inference; use `runs.cancel(runID)` explicitly. A conversation ID is not a credential. Keep the key in your backend and authenticate your end users before granting access to conversations.

Defaults: 30-second request/stream-connection timeout, two request retries, two observer reconnections, 8 MiB JSON response limit, 1 MiB SSE frame limit. Set a longer `timeoutMs` for long-running agents. Retries preserve idempotency keys; persist your own key to recover writes across process restarts. No automatic model fallback.

Errors are typed: `APIError` includes status, code and requestID; `TransportError`, `ProtocolError`, `TimeoutError` and `AbortError` identify client/transport failures. HTTP is restricted to loopback unless explicitly enabled. Redirects never forward credentials.

See the repository root README and `RELEASING.md` for runnable Go/Node examples, tests, local API setup, limitations and verification evidence. The SDK is backend-only and requires an authorized Fazpi integration key.

## PDF attachments (0.2.0)

Send `files: [{ name: "documento.pdf", content_base64: pdf.toString("base64") }]`
with `conversations.messages.create`. Up to five PDFs, 10 MiB per PDF and 20 MiB
combined. Use `text: ""` for PDF-only messages and reuse the same idempotency key
when retrying. The matching server update must be deployed. History and message
events include safe `files` metadata. See the repository README for full examples.
