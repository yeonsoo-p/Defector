# Defector — System Architecture

> **License:** MIT (Clean-Room) · **Repo:** `defector` (cross-platform dev → Linux prod)  
> Self-hosted, Jira-class issue tracker for **Bitbucket Cloud** teams with lossless exit portability (`PIAF v1` + **GitHub Cloud** / **GitLab** CLI exporters). Zero third-party vendor/game assets or trademarks.

---

## 1. Topology & Network Isolation

```mermaid
flowchart TB
    BBHook["Bitbucket Cloud Webhooks"] -->|"HTTPS -> WAN :443 -> Host :8443"| ProxyPub["Caddy / Nginx Public VHost\nONLY POST /webhooks/bitbucket/{uuid}"]
    Browser["Team Browsers (LAN / VPN)"] -->|"HTTPS -> Host LAN_IP :443 (Never Forwarded)"| ProxyInt["Caddy / Nginx Internal VHost\nHTTP/2 UI + API + SSE"]

    ProxyPub --> L8081["defector :8081\nHMAC-SHA256 + <200ms 202 Ack"]
    ProxyInt --> L8080["defector :8080\nnet/http + CrossOriginProtection + SSE"]

    subgraph App["Single Go Binary (defector, -tags embedui)"]
        L8081 --> Mods["internal/modules/\nidentity | projects | issues | workflows | boards | vcs | query | migration"]
        L8080 --> Mods
        L9090["defector :9090 -> Host 127.0.0.1:9090 (/metrics)"]
    end

    Mods --> PG[("PostgreSQL 18 (Debian + ICU)\nVOLUME /var/lib/postgresql")]
    Mods --> Blobs[("AttachmentStore\nos.Root SHA-256 FS")]
    Mods -->|"Outbound HTTPS"| Ext["Bitbucket Cloud / GitHub Cloud / GitLab"]
```

- **Physical Port Isolation:** Container binds `0.0.0.0:{8080,8081,9090}`. Compose publishes public webhooks on `0.0.0.0:8443:8443` (sole router port forward), internal UI/API on `<LAN-IP>:443:443` (never forwarded), and metrics on `127.0.0.1:9090:9090`.
- **Two Explicit Origins:** Configure `INTERNAL_BASE_URL` (OAuth `redirect_uri`, UI links) and `WEBHOOK_BASE_URL` (Bitbucket webhook registration) separately.
- **Reverse Proxies (`deploy/Caddyfile` & `deploy/nginx.conf`):** Both enforce HTTP/2, preserve `Host $http_host`, stream SSE unbuffered, cap webhooks at `2 MiB`, and mirror `MAX_ATTACHMENT_BYTES` on internal `:443`.
- **State Boundary:** All persistent state lives in PostgreSQL 18 and `AttachmentStore`.

---

## 2. Repository Layout & Blast-Radius Modularity

```text
defector/
├── AGENTS.md / CLAUDE.md       # Single root rules file (CLAUDE.md = @AGENTS.md)
├── .agents/skills/             # On-demand runbooks (bitbucket, migration, build-and-api)
├── .gitattributes              # * text=auto eol=lf
├── go.mod                      # Runtime Go deps only (strict MIT-family allowlist)
├── tools/
│   └── build/                  # Pure-Go cross-platform build/codegen/check runner (pinned codegen versions)
├── cmd/defector/               # serve | db migrate | admin breakglass-token | migrate | healthcheck
├── api/openapi/openapi.yaml    # Canonical OpenAPI 3.0.3 contract
├── migrations/                 # embed.go + single linear append-only PG 18 SQL sequence + AGENTS.md
├── internal/
│   ├── AGENTS.md
│   ├── gen/
│   │   ├── openapi/            # Generated Go server/DTOs (committed)
│   │   └── sqlc/<module>/      # Per-module generated SQL packages (committed)
│   ├── platform/               # config, db, jobs, notify, storage, crypto, httpserver
│   └── modules/                # Bounded domains; each owns its queries/ and public Service API
│       ├── identity/           # AuthProvider, Bitbucket OAuth BFF, sessions, break-glass, RBAC
│       ├── projects/           # Projects, memberships, issue_types, labels, components, versions
│       ├── issues/             # Issues, LexoRank, comments, attachments, custom fields, issue_history
│       ├── workflows/          # Seeded statuses/transitions, guards, VCS automation rules
│       ├── boards/             # Boards, columns, sprints, burndown/velocity
│       ├── vcs/                # VcsProvider + vcs/bitbucket adapter
│       ├── query/              # Shared Filter AST + RBAC SQL compiler + FQL parser
│       └── migration/          # PIAF v1 + migration/github + migration/gitlab CLI exporters
├── pkg/                        # Zero internal/ imports (fql/, lexorank/, apperr/)
├── web/                        # embed.go (-tags embedui) + embed_dev.go + React 19 SPA + AGENTS.md
├── deploy/                     # docker-compose.yml, Caddyfile, nginx.conf, backup scripts + AGENTS.md
└── docs/architecture.md        # Single living current-truth spec (git log holds history)
```

- **Enforced Boundaries (`depguard`):** Cross-module writes go strictly through each module's public Service API. `internal/gen/sqlc/<mod>` is importable only by `<mod>` (plus `query` for read-side joins). `pkg/` cannot import `internal/`.

---

## 3. Locked Stack

- **Backend:** Go 1.25+ (1.27 target on Linux; `net/http.ServeMux`, `http.CrossOriginProtection`, `os.Root`, `log/slog`, `embed`, `testing/synctest`), `pgx/v5`, `sqlc` (`emit_empty_slices: true`, single standardized UUID type), `goose/v3`, OpenAPI 3.0.3 + `oapi-codegen/v2` (`std-http-server`), RFC 9457 `application/problem+json`, `yuin/goldmark`, `prometheus/client_golang`. Pure Go (`CGO_ENABLED=0`); use `path` (not `filepath`) for `io/fs` / `embed`.
- **Database:** PostgreSQL 18 (`postgres:18` Debian + explicit ICU collation on user-facing text sort columns, `DEFAULT uuidv7()`, `pg_trgm`, `'simple'` FTS).
- **Frontend:** React 19 + React Compiler 1.0, TypeScript 5, Vite 8 (Rolldown) + `@rolldown/plugin-babel` (`reactCompilerPreset`), pnpm, Tailwind CSS v4, `@radix-ui/react-*`, `lucide-react`, `@tanstack/react-router`, `@tanstack/react-query` v5, `openapi-typescript` + `openapi-fetch`, `@dnd-kit/react`, CodeMirror 6 (lazy-loaded: canonical Markdown editor + FQL bar), `react-markdown` + `remark-gfm` + `rehype-sanitize`, Zod v4.

---

## 4. Data, Async, Real-Time & Security Invariants

### 4.1 Schema & Data Integrity
- **Real FKs + Read Joins:** Schemas (`identity`, `projects`, `issues`, `workflows`, `boards`, `vcs`, `migration`, `outbox`) namespace ownership while enforcing cross-schema Foreign Keys and allowing read-side joins.
- **Deterministic Identifiers & Ordering:**
  - `id UUID PRIMARY KEY DEFAULT uuidv7()`.
  - Issue numbers allocated via a per-project counter row incremented inside the insert transaction + `UNIQUE(project_id, number)` (never reused; `issues.issue_key_aliases` preserves moved keys).
  - `priority_key TEXT` + `priority_rank SMALLINT NOT NULL` (`10`..`50`).
  - `rank TEXT COLLATE "C" NOT NULL` (exempt from ICU collation), ordered by `(rank, id)`.
  - Spaced `projects.issue_types.hierarchy_level SMALLINT` (`0=subtask`, `10=standard`, `20=epic`, leaving `30+`).
  - Seeded `workflows.workflow_statuses` (`category IN ('todo','in_progress','done','cancelled')`) and `workflows.workflow_transitions` tables from Phase 1.
  - Typed custom fields reference stable `option_id UUID` in `issues.custom_field_options`.
- **Canonical Markdown, Mentions & Attachments:**
  - Raw CommonMark/GFM stored verbatim; inline base64 `data:` images rejected.
  - Mentions stored as `@[Display Name](user:<uuid>)`: frontend converts `user:` links via a `remark` plugin before `rehype-sanitize`; server extracts mentions from the `goldmark` AST.
  - Attachments use host-free `/api/v1/attachments/{uuid}`, stored by UUID/SHA-256 via `os.Root`. Physical SHA-256 blobs are garbage-collected only when zero active or `<24h`-soft-deleted DB rows reference that hash. Served with `nosniff` + `sandbox` CSP; SVG/HTML forced `Content-Disposition: attachment`.
- **Search & Audit History:**
  - `tsvector('simple', ...)` + `pg_trgm` GIN indexes on `title` and `description`.
  - Append-only `issues.issue_history` active from Phase 1 inside the write transaction.

### 4.2 Jobs, SSE & Automation Safety
- **Job Queue (`outbox.jobs`):** Postgres `FOR UPDATE SKIP LOCKED` with short claim-and-commit transactions (`locked_until`, `attempts`, heartbeat, idempotent handlers, backoff, `dead` state). `vcs.webhook_deliveries` stores idempotency/audit only (`UNIQUE(connection_id, delivery_uuid)`).
- **Invalidate-Only HTTP/2 SSE (`GET /api/v1/events/stream`):** One dedicated `pgx.Conn` `LISTEN` hub per server process fans out minimal invalidation notices in memory. On `LISTEN` reconnect, broadcast `invalidate_all`; on client reconnect, invalidate TanStack Query caches. Active streams revalidate sessions every 60s, emit keepalives, have `WriteTimeout: 0`, and cancel cleanly on `SIGTERM`.
- **Anti-Looping:** Halt automation in Go code at `automation_depth >= 5` (never via a DB `CHECK` that aborts user writes).

### 4.3 Security & RBAC
- **CSRF (`http.CrossOriginProtection` on `:8080` only):** All state-changing routes (including logout and break-glass redemption) are `POST`.
- **RBAC Everywhere:** Shared Filter AST wraps predicates as `WHERE i.project_id = ANY($1::uuid[]) AND (<expr>)` with field/sort allowlists and `SET LOCAL statement_timeout = '3000ms'`. Attachments, aliases, autocomplete, cross-project links, and SSE notices resolve the issue's current `project_id` and re-check access. Enforced by an OpenAPI-generated cross-project isolation test in CI.
- **Encryption at Rest:** AES-256-GCM with row-bound AAD and `key_version` covers OAuth tokens, VCS tokens, and webhook HMAC secrets. Master key is backed up separately and verified in restore drills.
- **CSP (Tested on Embedded Build in CI):** `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob:; frame-ancestors 'none'; object-src 'none'`.

---

## 5. Bitbucket Cloud Auth & VCS Invariants

*(API endpoints, credential plan details, and payload specifics live in `.agents/skills/bitbucket/SKILL.md`.)*

- **OAuth 2.0 BFF (No PKCE):** Confidential server-side flow with single-use `state` cookie (`__Host-oauth_tx`) and `__Host-sid` (`HttpOnly; Secure; SameSite=Lax`, SHA-256 hashed in DB). Fail-closed workspace allowlist (`AUTH_BITBUCKET_ALLOWED_WORKSPACES`); 12h re-check revokes only on `401/403/404`. Token refresh uses in-process `singleflight` keyed by `user_id` with `context.WithoutCancel(ctx)` + `10s` timeout.
- **Break-Glass Admin CLI:** `defector admin breakglass-token` binds to a seeded `system` `workspace_admin` row in `identity.users`, stores the token hashed at rest, prints the raw 15-minute token to CLI stdout only, and redeems atomically via `POST`.
- **Webhooks & VCS RBAC:** `POST /webhooks/{provider}/{connection_id}` verifies constant-time HMAC-SHA256 over raw body (reject unsigned `401`), dedupes on `X-Request-UUID`, acks `202` in `<200ms`, fetches truncated pushes cleanly, dedups `(repo_id, sha)`, and suppresses Smart Commit actions on forced pushes. Keys resolve only within projects bound to that connection; Smart Commit actions require the commit author's verified email to map to an active user with transition permission. Self-posted static PR comments are detected by HTML marker.

---

## 6. Exit Portability (`PIAF v1` & CLI Exporters)

*(GitHub Cloud & GitLab endpoints, tier fallbacks, and pacing live in `.agents/skills/migration/SKILL.md`.)*

- **Single-Snapshot Lossless Archive (`PIAF v1`):** Exported inside one `REPEATABLE READ READ ONLY` Postgres transaction paired with `>=24h` blob soft-delete grace period; CI verifies manifest + JSONL + SHA-256 checksum round-trip.
- **Checkpointed CLI Exporters (`defector migrate`):** Splices rewritten links/keys via `goldmark` byte-offset AST, tracks `id_mappings` checkpoints + hidden idempotency markers for crash-safe `SIGKILL` resume, and runs external target exports strictly as `workspace_admin` through a post-DNS `DialContext` SSRF-safe client (operator-only `MIGRATION_ALLOWED_PRIVATE_CIDRS`), purging ephemeral PATs on completion.

---

## 7. Build, Codegen, Backup & CI Pipeline

- **Deterministic Build (`go run ./tools/build <target>`):**
  1. `openapi.yaml` → pinned `oapi-codegen` → `internal/gen/openapi/` & `gen:api` → `web/src/gen/api.d.ts`.
  2. `migrations/` + per-module queries → pinned `sqlc generate` → `internal/gen/sqlc/<mod>/`.
  3. `web/` → `tsc --noEmit` + `vite build` → `web/dist/` (gitignored).
  4. Binary → `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags embedui` (paired with `!embedui` stub so `go test` / `gopls` run without Node). Embed `migrations/*.sql` via `migrations/embed.go` and import `_ "time/tzdata"`.
- **Distroless Container (CI-Built Only):** `node:22-alpine` → `golang:1.25-alpine` (or `1.27`) → `gcr.io/distroless/static-debian12:nonroot` (UID `65532`; data dir pre-owned by `65532`). Includes `defector healthcheck`. One-shot `defector db migrate` runs before `defector serve`; server refuses startup on schema mismatch.
- **Backups:** Daily `pg_dump --format=custom` followed by `restic` attachment sync inside the `>=24h` blob grace period, plus separately backed-up AES-GCM master key.
- **CI Gates (Every PR):**
  1. `gitleaks`, zero-CRLF check, codegen drift (`git diff --exit-code`).
  2. `go vet`, pinned `golangci-lint` binary (`depguard`), `go test -race ./...`.
  3. Real `postgres:18` integration tests (`up -> down -> up`, OpenAPI cross-project RBAC isolation).
  4. Web `tsc --noEmit`, lint, `vite build`.
  5. `govulncheck ./...` + `trivy fs --scanners license,vuln .` scoped to shipped runtime deps (root `go.mod` + `web` production deps).
  6. Container smoke test under **both Caddy and Nginx**: embedded `/` returns `200` with CSP intact, SSE arrives unbuffered, cross-site `POST` returns `403`, unsigned webhook returns `401`, `defector healthcheck` passes.
