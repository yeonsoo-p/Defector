-- name: ListProjectIssues :many
SELECT id, project_id, issue_number, status_id, title, priority_key, priority_rank, rank, version, created_at
FROM issues.issues
WHERE project_id = $1
ORDER BY rank COLLATE "C" ASC, id ASC
LIMIT $2;

-- name: UpdateIssueStatusReturningDiff :one
UPDATE issues.issues
SET status_id = $2,
    version = version + 1,
    updated_at = now()
WHERE id = $1
  AND version = $3
RETURNING
    id,
    project_id,
    OLD.status_id AS old_status_id,
    NEW.status_id AS new_status_id,
    NEW.version AS new_version;
