# Changelog

## 0.3.0

- Download assistant-published files with live conversation authorization and a 20 MiB bound.
- Go `DownloadFile` and TypeScript `conversations.files.download` return the original binary bytes.
- Message `run_id` supports collecting all outputs from a run, including file-only messages.
- Requires the matching server update for output downloads.

## 0.2.0

- Send up to five PDFs with a message, including file-only turns (10 MiB per PDF,
  20 MiB combined). The server stores files atomically with idempotent messages.
- Go and TypeScript input types and safe file metadata in history and SSE.
- Requires the matching PDF-capable Fazpi server deployment.

## 0.1.0

First backend-only Go and TypeScript/JavaScript SDK release.

- Agent and group inference with persistent conversations and cross-language resumption by ID.
- Text responses and sanitized agent/tool/compaction/run activity over resumable SSE.
- History pagination, execution inspection and explicit cancellation.
- Server API keys, bounded retries and idempotent writes, configurable transport and timeouts.
- Tools run in Fazpi; private reasoning, arguments/results and administrative context are not public events.
- No browser SDK, UI or remote browser/computer control endpoints.

Validated locally against isolated PostgreSQL and the real Fazpi runtime, including Claude Sonnet 5.5 and six real clock tool executions. The API is deployed separately from these clients.
