-- name: UpsertUserBySub :one
INSERT INTO users (sub)
VALUES ($1)
ON CONFLICT (sub) DO UPDATE SET sub = EXCLUDED.sub
RETURNING id, sub, created_at;

-- name: UserExists :one
SELECT EXISTS(SELECT 1 FROM users WHERE id = $1);

-- name: ListUsers :many
SELECT id, sub, created_at
FROM users
ORDER BY created_at ASC, id ASC;

-- name: DeleteUser :execrows
DELETE FROM users
WHERE id = $1;

-- name: CreateProject :one
INSERT INTO projects (name, plan)
VALUES ($1, $2)
RETURNING id, name, plan, created_at;

-- name: InsertProjectMember :exec
INSERT INTO project_members (project_id, user_id, role)
VALUES ($1, $2, $3)
ON CONFLICT (project_id, user_id) DO NOTHING;

-- name: ListProjectsByUser :many
SELECT p.id, p.name, p.plan, p.created_at
FROM projects p
INNER JOIN project_members pm ON pm.project_id = p.id
WHERE pm.user_id = $1
ORDER BY p.created_at DESC, p.id DESC;

-- name: IsProjectMember :one
SELECT EXISTS(
    SELECT 1
    FROM project_members
    WHERE project_id = $1 AND user_id = $2
);

-- name: ListProjectMemberIDs :many
SELECT user_id
FROM project_members
WHERE project_id = $1;

-- name: GetProjectPlanForUpdate :one
SELECT p.plan
FROM projects p
INNER JOIN project_members pm ON pm.project_id = p.id
WHERE p.id = $1 AND pm.user_id = $2
FOR UPDATE OF p;

-- name: CountRunningSandboxes :one
SELECT COUNT(*)
FROM sandboxes
WHERE project_id = $1 AND status = 'running';

-- name: InsertSandbox :one
INSERT INTO sandboxes (project_id, created_by, status)
VALUES ($1, $2, 'running')
RETURNING id, project_id, created_by, status, created_at, stopped_at;

-- name: ListSandboxesByProject :many
SELECT s.id, s.project_id, s.created_by, s.status, s.created_at, s.stopped_at
FROM sandboxes s
INNER JOIN project_members pm ON pm.project_id = s.project_id
WHERE s.project_id = $1
  AND pm.user_id = $2
  AND (sqlc.narg('cursor_id')::uuid IS NULL OR s.id < sqlc.narg('cursor_id')::uuid)
ORDER BY s.id DESC
LIMIT $3;

-- name: StopSandbox :one
UPDATE sandboxes s
SET status = 'stopped',
    stopped_at = COALESCE(s.stopped_at, now())
FROM project_members pm
WHERE s.id = $1
  AND pm.project_id = s.project_id
  AND pm.user_id = $2
RETURNING s.id, s.project_id, s.created_by, s.status, s.created_at, s.stopped_at;
