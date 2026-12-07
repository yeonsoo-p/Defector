# Backend Rules (`internal/`)

- Use Go stdlib `net/http.ServeMux` and `http.CrossOriginProtection` (mounted on `:8080` only; never `:8081`).
- Never set a global `http.Server.WriteTimeout` (use `ReadHeaderTimeout` + per-route deadlines so SSE and export streams stay open).
- Return RFC 9457 `application/problem+json` errors for all `/api/v1/*` failures (`409 VERSION_CONFLICT`, `422 WORKFLOW_GUARD_FAILED`).
- All state-changing routes (including logout and break-glass token redemption) must be `POST`.
- Place module SQL queries under `internal/modules/<mod>/queries/` so `sqlc` generates into `internal/gen/sqlc/<mod>/`. Never import another module's `sqlc` package for writes.
- Every query/attachment/alias/SSE path resolves the issue's current `project_id` and checks caller RBAC. Shared Filter AST wraps user expressions as `WHERE i.project_id = ANY($1::uuid[]) AND (<expr>)` with `SET LOCAL statement_timeout = '3000ms'`.
- Keep `outbox.jobs` claims in short transactions setting `locked_until` + `attempts`; never hold DB locks across outbound HTTP calls.
- Encrypt OAuth tokens, VCS tokens, and webhook HMAC secrets with AES-256-GCM + row-bound AAD + `key_version`. Never log raw secrets or break-glass tokens.
- Use `os.Root` with UUID/SHA-256 paths for attachment storage; enforce `MAX_ATTACHMENT_BYTES`; serve SVG/HTML strictly as `Content-Disposition: attachment` with `nosniff`.
- Extract `@[Display](user:<uuid>)` mentions from the `goldmark` AST, never regex.
