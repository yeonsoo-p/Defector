# Defector — Agent Rules

Defector is an MIT-licensed, clean-room, self-hosted issue tracker for Bitbucket Cloud teams with lossless exit portability to GitHub Cloud and GitLab. Full system architecture: `docs/architecture.md`.

## Repository Rules (Non-Negotiable)

1. **Git is the sole history.** Never create ADRs, status diaries, changelog sections, or tombstone comments ("previously we used X", "removed Y"). Docs and comments state only current truth; put rationale in Conventional Commit messages.
2. **Zero clutter.** Never leave scratch scripts, `.bak` files, unrequested summary docs, or speculative dead interfaces/columns in the repo.
3. **Clean-room MIT only.** Shipped runtime dependencies (root `go.mod` and `web/` production dependencies) must use MIT, Apache-2.0, BSD, ISC, 0BSD, Unlicense, CC0-1.0, Zlib, or PostgreSQL licenses. Never copy Jira/Atlassian trademarks (e.g., "JQL"), UI assets, or proprietary code.
4. **Module blast-radius isolation.** Cross-module writes go strictly through each module's public Service API. `internal/gen/sqlc/<mod>` is owned by `<mod>` (plus `query` for read-side joins). `pkg/` must never import `internal/`.
5. **Contract-first generation.** Never hand-edit `internal/gen/**` or `web/src/gen/**`. Edit `api/openapi/openapi.yaml` or module SQL queries and run `go run ./tools/build gen`.
6. **Cross-OS discipline.** All tracked files use `LF` line endings (`.gitattributes`). Always use `path` (never `filepath`) for `io/fs` / `embed`. Keep pure Go (`CGO_ENABLED=0`).

## Layout

- `cmd/defector/` — CLI entrypoint (`serve`, `db migrate`, `admin breakglass-token`, `migrate`, `healthcheck`)
- `internal/platform/` — Cross-cutting infrastructure (`config`, `db`, `jobs`, `notify`, `storage`, `crypto`, `httpserver`)
- `internal/modules/` — Bounded domains (`identity`, `projects`, `issues`, `workflows`, `boards`, `vcs`, `query`, `migration`)
- `internal/gen/` — Generated OpenAPI server & per-module `sqlc` packages
- `pkg/` — Zero-internal-dep libraries (`fql`, `lexorank`, `apperr`)
- `api/openapi/` — OpenAPI 3.0.3 contract & `oapi-codegen` config
- `migrations/` — `embed.go` + single linear append-only PostgreSQL 18 SQL sequence
- `tools/` — Pure-Go `tools/build` runner with pinned codegen tool versions (isolated from root `go.mod`)
- `web/` — React 19 + TypeScript + Vite 8 SPA (`-tags embedui`)
- `deploy/` — `docker-compose.yml`, `Dockerfile`, `Caddyfile`, `nginx.conf`

## Commands

- `go run ./tools/build gen` — Regenerate OpenAPI (Go + TS) and per-module `sqlc`
- `go run ./tools/build test` — Run Go unit tests (works without Node/Vite)
- `go run ./tools/build web` — Typecheck and build `web/dist`
- `go run ./tools/build build-linux` — Cross-compile `linux/amd64` static binary with embedded SPA

## On-Demand Skills

Read the relevant skill before working in these areas:
- `.agents/skills/bitbucket/SKILL.md` — Bitbucket Cloud OAuth, token tiers, webhooks, truncated pushes
- `.agents/skills/migration/SKILL.md` — `PIAF v1`, GitHub Cloud & GitLab APIs, tier gates, pacing
- `.agents/skills/build-and-api/SKILL.md` — OpenAPI 3.0.3 codegen, per-module `sqlc`, `-tags embedui`
