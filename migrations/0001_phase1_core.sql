-- +goose Up

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE SCHEMA IF NOT EXISTS identity;
CREATE SCHEMA IF NOT EXISTS projects;
CREATE SCHEMA IF NOT EXISTS workflows;
CREATE SCHEMA IF NOT EXISTS issues;
CREATE SCHEMA IF NOT EXISTS outbox;

CREATE TABLE identity.users (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    username        TEXT NOT NULL UNIQUE,
    display_name    TEXT NOT NULL,
    email           TEXT,
    avatar_url      TEXT,
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'shadow', 'disabled', 'system')),
    workspace_role  TEXT NOT NULL DEFAULT 'member' CHECK (workspace_role IN ('workspace_admin', 'member', 'viewer')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE projects.projects (
    id                UUID PRIMARY KEY DEFAULT uuidv7(),
    key               TEXT NOT NULL UNIQUE CHECK (key ~ '^[A-Z][A-Z0-9]{1,9}$'),
    name              TEXT NOT NULL,
    next_issue_number BIGINT NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE projects.issue_types (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id      UUID NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    slug            TEXT NOT NULL,
    name            TEXT NOT NULL,
    hierarchy_level SMALLINT NOT NULL DEFAULT 10 CHECK (hierarchy_level >= 0),
    UNIQUE (project_id, slug)
);

CREATE TABLE workflows.workflow_statuses (
    id          UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id  UUID NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    slug        TEXT NOT NULL,
    name        TEXT NOT NULL,
    category    TEXT NOT NULL CHECK (category IN ('todo', 'in_progress', 'done', 'cancelled')),
    position    INTEGER NOT NULL DEFAULT 0,
    UNIQUE (project_id, slug)
);

CREATE TABLE workflows.workflow_transitions (
    id             UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id     UUID NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    from_status_id UUID REFERENCES workflows.workflow_statuses(id) ON DELETE CASCADE,
    to_status_id   UUID NOT NULL REFERENCES workflows.workflow_statuses(id) ON DELETE CASCADE,
    name           TEXT NOT NULL
);

CREATE TABLE issues.issues (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id      UUID NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    issue_number    BIGINT NOT NULL,
    issue_type_id   UUID NOT NULL REFERENCES projects.issue_types(id),
    status_id       UUID NOT NULL REFERENCES workflows.workflow_statuses(id),
    title           TEXT NOT NULL,
    description_md  TEXT NOT NULL DEFAULT '',
    priority_key    TEXT NOT NULL DEFAULT 'medium',
    priority_rank   SMALLINT NOT NULL DEFAULT 30 CHECK (priority_rank BETWEEN 10 AND 50),
    rank            TEXT COLLATE "C" NOT NULL,
    assignee_id     UUID REFERENCES identity.users(id) ON DELETE SET NULL,
    reporter_id     UUID NOT NULL REFERENCES identity.users(id),
    version         INTEGER NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, issue_number)
);

CREATE INDEX idx_issues_board_rank ON issues.issues (project_id, status_id, rank COLLATE "C", id);
CREATE INDEX idx_issues_priority ON issues.issues (project_id, priority_rank DESC, id);
CREATE INDEX idx_issues_title_trgm ON issues.issues USING gin (title gin_trgm_ops);
CREATE INDEX idx_issues_search_simple ON issues.issues USING gin (to_tsvector('simple', title || ' ' || description_md));

CREATE TABLE issues.issue_history (
    id                   UUID PRIMARY KEY DEFAULT uuidv7(),
    issue_id             UUID NOT NULL REFERENCES issues.issues(id) ON DELETE CASCADE,
    project_id           UUID NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    actor_id             UUID NOT NULL REFERENCES identity.users(id),
    field_name           TEXT NOT NULL,
    old_value            TEXT,
    new_value            TEXT,
    from_status_category TEXT,
    to_status_category   TEXT,
    occurred_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_issue_history_analytics ON issues.issue_history (project_id, field_name, occurred_at);

CREATE TABLE outbox.jobs (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    queue           TEXT NOT NULL DEFAULT 'default',
    kind            TEXT NOT NULL,
    payload         JSONB NOT NULL,
    status          TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'dead')),
    attempts        INTEGER NOT NULL DEFAULT 0,
    max_attempts    INTEGER NOT NULL DEFAULT 5,
    run_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until    TIMESTAMPTZ,
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_outbox_jobs_claim ON outbox.jobs (queue, run_at) WHERE status = 'queued';

-- +goose Down
DROP SCHEMA IF EXISTS outbox CASCADE;
DROP SCHEMA IF EXISTS issues CASCADE;
DROP SCHEMA IF EXISTS workflows CASCADE;
DROP SCHEMA IF EXISTS projects CASCADE;
DROP SCHEMA IF EXISTS identity CASCADE;
