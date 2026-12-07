---
name: bitbucket
description: >-
  Verified Bitbucket Cloud OAuth 2.0, credential tiers, REST API v2, webhook,
  truncated push, and native dev-panel integration rules for Defector. Load
  before touching internal/modules/identity (OAuth) or internal/modules/vcs.
---

# Bitbucket Cloud Integration Runbook

## OAuth 2.0 User Login (No PKCE)
- Bitbucket Cloud does **not** support PKCE. Use a confidential server-side BFF (`client_id` + `client_secret`) with single-use `state` bound to `__Host-oauth_tx`.
- Authorization URL: `https://bitbucket.org/site/oauth2/authorize?client_id={ID}&response_type=code&state={STATE}`
- Token exchange/refresh: `https://bitbucket.org/site/oauth2/access_token` (HTTP Basic `client_id:client_secret`). Access token TTL is **2 hours (7,200s)**.
- Scopes are statically locked on the OAuth consumer (`account`, `email`, optional `repository:write` for per-user branch creation). Inspect active scopes via `x-oauth-scopes`.
- Profile & email: `GET /2.0/user` omits email — also call `GET /2.0/user/emails` (`is_primary && is_confirmed`). Primary external identity key is immutable `account_id`; also store `uuid` for commit/webhook matching.
- Workspace allowlist gate: `GET /2.0/user/workspaces/{workspace}/permission` (admit on `200` with allowed role; deny on `401/403/404` -> `/login?error=workspace_not_allowed`). On 12h background re-check, revoke sessions ONLY on `401/403/404` — never on `5xx`/`429`/timeout.
- Token refresh concurrency: use in-process `singleflight` keyed by `user_id` with `context.WithoutCancel(ctx)` + `10s` timeout. Never hold a PostgreSQL row lock across network I/O.

## Repository / Bot Credentials (No App Passwords)
- App Passwords are retired and never supported.
- Support three credential modes:
  1. **Repository Access Token** (Free / Standard / Premium): per-repo `Authorization: Bearer <token>`, per-repo webhook registration, 25 tokens/repo cap, immutable explicit non-implicit scopes (`read:*` + `write:*`).
  2. **Atlassian Scoped API Token** (Free / Standard / Premium): HTTP Basic `<email>:<token>`, 1–365 day expiry (track `token_expires_at` with 14-day pre-expiry warning).
  3. **Workspace Access Token** (Premium plan only): workspace-wide `Bearer` token; cannot call workspace-admin user endpoints.

## Webhooks & Truncated Pushes (`:8081`)
- Route: `POST /webhooks/bitbucket/{connection_id}` (max body `2 MiB`).
- Verify `X-Hub-Signature: sha256=<hex>` over exact raw bytes with constant-time `hmac.Equal`. Reject unsigned requests (`401`).
- Deduplicate on `X-Request-UUID` in `vcs.webhook_deliveries`, enqueue `outbox.jobs`, and return `202 Accepted` in `<200ms` (Bitbucket timeout is 10s with 2 retries).
- `repo:push` truncation: when `change.truncated == true`, fetch commits via `change.links.commits.href` (when `change.old == null` on a new branch, exclude default branch and cap at 100 commits; skip when `change.new == null`). Dedup on `(repo_id, sha)`.
- On `change.forced == true`, link commits to issues without executing Smart Commit transitions/comments.
- Issue key RBAC: resolve extracted keys ONLY within projects bound to that VCS connection. Smart Commit actions require the commit author's verified email to map to an active Defector user with transition permission; otherwise link-only.

## Native Dev Parity & PR Comments
- **Draft PRs:** `draft` (`is_draft`) gates review auto-transitions until marked ready (`pullrequest:updated` flipping `draft: true -> false`).
- **Static PR Link-Back Comment:** Post once with `<!-- defector-links -->`. Detect self-authored comments by marker (not user account, since a Scoped API Token may belong to a human).
- **Deployments Gap:** Bitbucket has no `deployment:*` webhook. Trigger debounced `GET .../deployments/` + `/environments/` syncs from `repo:commit_status_*` + `pipeline:span_created` + rate-aware polling (`updated_on` filters; stay under 1,000 req/hr).
- **Extended endpoints:** PR Tasks (`GET .../pullrequests/{id}/tasks`), Effective Default Reviewers (`GET .../effective-default-reviewers`), Branching Model (`GET .../branching-model`), Code Insights (`GET .../commit/{sha}/reports`).
- **Pagination SSRF Guard:** Validate Bitbucket `next` pagination URLs strictly to `https://api.bitbucket.org`.
