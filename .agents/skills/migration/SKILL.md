---
name: migration
description: >-
  Verified PIAF v1 portable archive format plus GitHub Cloud and GitLab
  (SaaS & self-hosted) API traps, tier fallbacks, and pacing rules for Defector.
  Load before touching internal/modules/migration.
---

# Exit Portability & Migration Runbook (`PIAF v1`, GitHub Cloud, GitLab)

## Stage 1: `PIAF v1` Archive
- Export inside a single PostgreSQL `REPEATABLE READ READ ONLY` transaction (ensuring exact point-in-time consistency) paired with >=24h attachment soft-delete grace period.
- Format: streaming `.tar.gz` containing `manifest.json` (`schema_version: "1.x"`, SHA-256 checksums), JSONL entity streams, and content-addressed blobs.
- Rewriting Markdown: parse with `yuin/goldmark` and splice rewritten attachment URLs and `#number` issue links by **source byte offsets** (skipping code blocks and inline code, preserving original Markdown verbatim).

## Stage 2: GitHub Cloud Exporter (`defector migrate`)
- **Target Hygiene:** Require a fresh, private, unwatched target repo with no team access (prevents watcher email storms).
- **Fidelity:** Label exports honestly as **Mapped + Provenance** (public GitHub APIs cannot backdate `created_at` or impersonate authors; embed original key, author, timestamps, and history digest in structured Markdown).
- **Sub-Issues & Dependencies Traps:**
  - Endpoints: `POST /repos/{owner}/{repo}/issues/{number}/sub_issues` and `POST .../dependencies/blocked_by`.
  - Payloads (`sub_issue_id`, `issue_id`) require the **internal numeric database `.id`**, NOT `#issue_number`! Store `remote_db_id BIGINT` and `remote_node_id` in `migration.id_mappings`.
  - Org Issue Types (`/orgs/{org}/issue-types`): org-owned repos only, max 25 types/org (fallback to `type:*` labels).
- **Projects v2 Trap:** Soft limit 50,000 items/project. `updateProjectV2Field` for `SINGLE_SELECT` and `ITERATION` is a **full replacement**—omitting existing option/iteration IDs wipes assignments! Always create fields upfront or execute strict **Read -> Merge (preserve IDs) -> Write**.
- **Attachments:** Never rely on undocumented `uploads.github.com` (fails `404` on GitHub App tokens and rejects PAT downloads on private repos). Default to a **separate private `<repo>-assets` repository** via batched Git Data API commits (`?raw=true`) + GitHub Releases API (`>25 MB`).
- **Rate Pacing & Resume:** Pace content creation under GitHub's secondary limits (**80 writes/min and 500 writes/hr**), persist `migration.id_mappings` after every call, and tag issues/comments with `<!-- piaf:id=UUID -->` for zero-duplicate `SIGKILL` resume. Close closed issues last.

## Stage 2: GitLab (SaaS & Self-Hosted CE/EE) Exporter
- **Tier Matrix & GraphQL Trap:**
  - **Premium & Ultimate only:** Mutually exclusive Scoped Labels (`key::value`), Epics (`WorkItem`), Iterations, Weights, and `blocks`/`is_blocked_by` issue links.
  - **Free / CE:** Native Tasks (`issue_type: "task"`, `parent_id: <numeric_db_id>`), `relates_to` links, Milestones, and plain non-exclusive labels work.
  - **Mandatory `__type` Introspection:** Querying Premium GraphQL widgets (e.g., `WorkItemWidgetWeight`) on Free/CE fails schema validation. Probe tier via `__type` introspection before building queries.
- **`Sudo` + `created_at` Trap:** Setting `created_at` requires Instance Admin or Project/Group Owner (`access_level = 50`) or is silently ignored. Combining Admin `Sudo: <non-owner>` evaluates permissions as the impersonated user and **drops `created_at`**. Default to safe **`admin_timestamps_provenance`** (Admin token backdates `created_at` and sets `iid` cleanly; Provenance Header records original author).
- **Uploads & Pacing:** Upload attachments via `POST /projects/:id/uploads` (SHA-256 deduped; validate **100 MiB** GitLab.com cap). Pace GitLab.com note creation at **`<=50 notes/min`** (hard cap 60/min; abrupt `429`).
- **SSRF & RBAC:** External targets and live migrations require `workspace_admin`, run through a post-DNS `DialContext` SSRF-safe HTTP client (operator-only `MIGRATION_ALLOWED_PRIVATE_CIDRS`), and purge ephemeral PATs immediately on completion/cancel.
