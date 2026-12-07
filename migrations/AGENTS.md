# Migration Rules (`migrations/`)

- Single linear, append-only PostgreSQL 18 SQL sequence (`0001_...sql`, `0002_...sql`). Never edit a migration already merged to `main`; use expand-and-contract for breaking schema changes.
- Target `postgres:18` (Debian + ICU). Primary keys use `UUID PRIMARY KEY DEFAULT uuidv7()`.
- Apply explicit ICU collation on user-facing sorted text columns, but keep LexoRank `rank TEXT COLLATE "C" NOT NULL` (ordered by `(rank, id)`).
- Enforce real cross-schema Foreign Keys (`identity`, `projects`, `issues`, `workflows`, `boards`, `vcs`, `migration`, `outbox`).
- Issue numbers use a per-project counter row incremented inside the insert transaction + `UNIQUE(project_id, number)` (never reused).
- Store ordered severity as `priority_rank SMALLINT NOT NULL` alongside `priority_key`.
- After adding a migration, run `go run ./tools/build gen` and verify `up -> down -> up` against real PostgreSQL 18.
