# Fazpi SDK

Official backend clients for the Fazpi API: **TypeScript/JavaScript on Node.js 20+** and **Go 1.23+**. Version **0.3.0**, MIT licensed.

| Client | Install |
| --- | --- |
| TypeScript / JavaScript | `npm install @fazpi-ai/sdk@0.3.0` |
| Go | `go get github.com/fazpi-ai/sdk/go@v0.3.0` |

## Supported features

- Agent and group inference with persistent conversation IDs.
- Resume a conversation across processes or languages without resending history.
- Visible messages, text deltas and public activity over resumable SSE: thinking, tool execution, compaction and run status, with agent attribution.
- Paginated history, execution inspection and explicit cancellation.
- Bounded retries, idempotent writes, configurable transport/timeouts and typed errors.

Tools execute inside Fazpi under the application's delegated permissions. Private reasoning, tool arguments/results, prompts and secrets are not public events. This release is backend-only: no browser SDK, UI, client-executed tools or remote browser/computer controls. Agents can still use their authorized server-side tools.

## TypeScript / JavaScript

```js
import { Fazpi } from '@fazpi-ai/sdk';

const client = new Fazpi({
  apiKey: process.env.FAZPI_API_KEY,
  baseURL: 'https://api.fazpi.ai/v2/api/v1',
  timeoutMs: 120_000,
});

const conversation = await client.conversations.create({
  subject_id: trustedUserID, // Derived from your backend's authenticated user.
  target: { type: 'agent', id: agentID }, // Use 'group' for a group.
});

const run = await client.conversations.messages.create(
  conversation.id,
  { text: 'What can you help me with?' },
  { idempotencyKey: durableOperationID },
);

for await (const event of client.runs.stream(run.id)) {
  if (event.type === 'text.delta') process.stdout.write(event.delta ?? '');
  if (event.type === 'activity') console.log(event.agent?.name, event.activity);
  if (event.type === 'run.error') console.error(event.run?.error);
  // Persist event.id after processing it. Keep cursors as strings.
}
```

Persist `conversation.id`. Another process, using either SDK with the same authorized application, can retrieve it and send the next message. The API retains its history and target.

```js
await client.conversations.retrieve(conversationID);
const next = await client.conversations.messages.create(conversationID, { text: 'Continue' });
const history = await client.conversations.messages.list(conversationID, { limit: 50 });
await client.runs.cancel(next.id);
```

To resume observation, use `client.runs.stream(runID, { after: lastProcessedEventID })`. This reconnects to the run without sending another user message. Closing the iterator or aborting its signal stops observation; use `runs.cancel` to cancel inference.

## Go

```go
package main

import (
    "context"
    "log"
    "os"
    "time"

    fazpi "github.com/fazpi-ai/sdk/go"
)

func main() {
    ctx := context.Background()
    client, err := fazpi.NewClient(fazpi.Options{
        APIKey: os.Getenv("FAZPI_API_KEY"),
        BaseURL: "https://api.fazpi.ai/v2/api/v1",
        Timeout: 2 * time.Minute,
    })
    if err != nil { log.Fatal(err) }
    conversation, err := client.RetrieveConversation(ctx, os.Getenv("FAZPI_CONVERSATION_ID"))
    if err != nil { log.Fatal(err) }
    run, err := client.CreateMessage(ctx, conversation.ID,
        fazpi.CreateMessageParams{Text: "Continue our conversation"}, fazpi.RequestOptions{})
    if err != nil { log.Fatal(err) }
    stream, err := client.StreamRun(ctx, run.ID, fazpi.StreamOptions{})
    if err != nil { log.Fatal(err) }
    defer stream.Close()
    for stream.Next() { log.Printf("%+v", stream.Event()) }
    if err := stream.Err(); err != nil { log.Fatal(err) }
}
```

Go provides context-aware `CreateConversation`, `RetrieveConversation`, `CreateMessage`, `ListMessages`, `RetrieveRun`, `CancelRun` and `StreamRun`. Streams expose `Next`, `Event`, `Err`, `Cursor` and `Close`. Always close streams and check `Err`. A terminal `run.error` is delivered as an event; inspect its `Run.Error` to distinguish failed inference from transport failure.

## Credentials and limits

Obtain a server key for an integration application with explicitly authorized workspace, agents/groups and tool scopes. Keep it in your backend's secret manager. A conversation ID is not a credential: your backend must authenticate end users and enforce which conversation each can access. Never trust an arbitrary browser-provided `subject_id` or expose the API key to the browser.

Defaults: 30-second request/observer-connection timeout, two request retries, two observer reconnections, 8 MiB JSON response limit and 1 MiB SSE frame limit. Configure a longer timeout for long-running agents. Persist explicit idempotency keys for durable writes across process restarts. HTTP is restricted to loopback unless explicitly enabled; redirects never forward the key. There is no automatic model fallback.

## Examples and development

Clone this repository and set `FAZPI_API_KEY`, `FAZPI_BASE_URL`, `FAZPI_TARGET_ID` and optionally `FAZPI_TARGET_TYPE=group`, `FAZPI_SUBJECT_ID`, `FAZPI_TEXT` or `FAZPI_CONVERSATION_ID`.

```sh
pnpm install --frozen-lockfile --ignore-scripts
pnpm --filter @fazpi-ai/sdk build
node typescript/examples/chat.mjs
GOWORK=off go -C go run ./examples/chat
```

Both examples are backend processes and support resumption using `FAZPI_CONVERSATION_ID`. The Node example imports the local build when run from this source checkout; installed applications use `@fazpi-ai/sdk`.

```sh
bash scripts/check-release.sh
```

The check builds/tests both SDKs, vets Go, audits the npm tarball and verifies package-name imports from a clean temporary project. It never publishes. The clients have also been validated against the real Fazpi runtime, including agent/group inference, clock tools and cross-language conversation recall with Claude Sonnet 5.5.

See [OpenAPI](openapi.json), [changelog](CHANGELOG.md), [release procedure](RELEASING.md) and [license](LICENSE). The server implementation and business logic are maintained separately; this repository contains only public clients, types, tests, examples and their API contract.

## Send PDF attachments

The PDF-capable server accepts up to five PDFs and 20 MiB combined per message (10 MiB per PDF).
Send text, files, or both; use `text: ""` for a PDF-only message. Filenames must
end in `.pdf`, contain no directories, and the bytes must identify a PDF.
Files are stored privately with the conversation and committed atomically with
the user message. Reuse the same idempotency key and payload when retrying.

```ts
import { readFile } from 'node:fs/promises';
await client.conversations.messages.create(conversationID, {
  text: 'Resume este documento',
  files: [{ name: 'documento.pdf', content_base64: (await readFile('documento.pdf')).toString('base64') }],
}, { idempotencyKey: 'documento-001' });
```

```go
pdf, err := os.ReadFile("documento.pdf")
if err != nil { return err }
run, err := client.CreateMessage(ctx, conversationID, fazpi.CreateMessageParams{
    Text: "Resume este documento",
    Files: []fazpi.InputFile{{Name: "documento.pdf", Content: pdf}},
}, fazpi.RequestOptions{IdempotencyKey: "documento-001"})
```

Go encodes `Content` as standard base64 automatically. TypeScript expects standard
base64 without a `data:` prefix. History and message events expose `files` metadata
(`id`, `name`, `media_type`, `size`), never the private storage location or bytes.
PDF upload support was introduced in v0.2.0 and requires the matching PDF-capable server.

## Download generated files (0.3.0)

Assistant messages in history and SSE include `files` metadata. Use each file ID
and its conversation ID with the authenticated download method; never put the
private API key or a storage URL in a browser. Downloads preserve the original
bytes and are bounded to 20 MiB. Staged uploads, files from other conversations,
and files outside the live application's grants return 404.

```ts
const bytes = await client.conversations.files.download(conversationID, file.id);
// Proxy bytes to your frontend through its own authenticated session.
```

```go
pdf, err := client.DownloadFile(ctx, conversationID, file.ID)
```

Use the message's `run_id` to collect all outputs from a run instead of taking
only the latest conversation message. A run can publish several files, followed
by a separate text message. Keep earlier files when processing later SSE events.
