# Defector

Self-hosted, MIT-licensed, clean-room Jira-class issue tracker built for **Bitbucket Cloud** teams with lossless exit portability (`PIAF v1` + **GitHub Cloud** and **GitLab** CLI exporters).

## Architecture

See [docs/architecture.md](docs/architecture.md).

## Commands

```bash
go run ./tools/build gen          # Regenerate OpenAPI (Go + TS) and per-module sqlc
go run ./tools/build test         # Run Go tests (no Node/Vite required)
go run ./tools/build web          # Typecheck and build web/dist
go run ./tools/build build-linux  # Cross-compile static linux/amd64 binary with embedded UI
```
