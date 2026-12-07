---
name: build-and-api
description: >-
  Deterministic OpenAPI 3.0.3 codegen, per-module sqlc generation, -tags embedui
  bundling, and Windows-to-Linux cross-compilation workflow for Defector. Load
  before modifying api/openapi/, sqlc.yaml, tools/build/, or Dockerfiles.
---

# Build, Codegen & API Contract Runbook

## Single Cross-Platform Entrypoint
Run all build and codegen tasks via `go run ./tools/build <target>` (works identically on Windows PowerShell 5.1 and Linux CI):
- `gen` — Regenerates Go OpenAPI server (`internal/gen/openapi/`), TS types (`web/src/gen/api.d.ts`), and per-module `sqlc` packages (`internal/gen/sqlc/<mod>/`).
- `test` — Runs `go test -race ./...` without requiring Node/Vite (`!embedui` stub).
- `web` — Runs `tsc --noEmit` and `vite build` into `web/dist/`.
- `build` — Builds native local binary with `-tags embedui`.
- `build-linux` — Cross-compiles `CGO_ENABLED=0 GOOS=linux GOARCH=amd64` static binary with `-tags embedui`.

## Isolated Tool Dependencies
- Never add `sqlc`, `oapi-codegen`, `goose`, or `golangci-lint` to root `go.mod` (keeps root `go.mod` strictly runtime MIT-compatible deps).
- Codegen Go tools (`oapi-codegen`, `sqlc`) are pinned in `tools/build/main.go` (using prebuilt binaries on `PATH` if installed, or pinned `go run pkg@version` fallback) so root `go.mod` holds strictly runtime deps.
- Install `golangci-lint` as a pinned prebuilt binary in CI/dev.

## Contract & Embedding Invariants
- Canonical API spec: `api/openapi/openapi.yaml` (OpenAPI **3.0.3** for full `oapi-codegen` + `openapi-typescript` compatibility).
- `sqlc.yaml` generates one Go package per module (`internal/gen/sqlc/<mod>`) from `internal/modules/<mod>/queries/` with `emit_empty_slices: true`.
- `web/embed.go` (`//go:build embedui`) embeds `all:dist`; `web/embed_dev.go` (`//go:build !embedui`) returns `nil`. Always use `path` (never `filepath`) for `io/fs` paths on Windows.
- `migrations/embed.go` embeds `*.sql` directly inside package `migrations`.
- Distroless containers have no shell or `curl`; use `/defector healthcheck` for Docker `HEALTHCHECK`.
