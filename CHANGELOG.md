# Changelog

## 0.1.0

First backend-only Go and TypeScript/JavaScript SDK release.

- Agent and group inference with persistent conversations and cross-language resumption by ID.
- Text responses and sanitized agent/tool/compaction/run activity over resumable SSE.
- History pagination, execution inspection and explicit cancellation.
- Server API keys, bounded retries and idempotent writes, configurable transport and timeouts.
- Tools run in Fazpi; private reasoning, arguments/results and administrative context are not public events.
- No browser SDK, UI or remote browser/computer control endpoints.

Validated locally against isolated PostgreSQL and the real Fazpi runtime, including Claude Sonnet 5.5 and six real clock tool executions. The API is deployed separately from these clients.
