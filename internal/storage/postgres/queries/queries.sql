-- name: GetUserBySub :one
SELECT id, sub, created_at
FROM users
WHERE sub = $1;

-- name: InsertUserIfNotExists :one
INSERT INTO users (sub)
VALUES ($1)
ON CONFLICT (sub) DO NOTHING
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
INSERT INTO projects (id, name, plan)
VALUES ($1, $2, $3)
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
  AND (sqlc.narg('cursor_id')::uuid IS NULL OR p.id < sqlc.narg('cursor_id')::uuid)
ORDER BY p.id DESC
LIMIT $2;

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
SELECT p.plan, pl.max_running_sandboxes
FROM projects p
INNER JOIN project_members pm ON pm.project_id = p.id
INNER JOIN plans pl ON pl.name = p.plan
WHERE p.id = $1 AND pm.user_id = $2
FOR UPDATE OF p;

-- name: UpsertPlan :one
INSERT INTO plans (name, max_running_sandboxes, project_rate_limit_per_min, user_rate_limit_per_min)
VALUES ($1, $2, $3, $4)
ON CONFLICT (name) DO UPDATE SET
    max_running_sandboxes = EXCLUDED.max_running_sandboxes,
    project_rate_limit_per_min = EXCLUDED.project_rate_limit_per_min,
    user_rate_limit_per_min = EXCLUDED.user_rate_limit_per_min
RETURNING name, max_running_sandboxes, project_rate_limit_per_min, user_rate_limit_per_min, created_at;

-- name: ListPlans :many
SELECT name, max_running_sandboxes, project_rate_limit_per_min, user_rate_limit_per_min, created_at
FROM plans
ORDER BY max_running_sandboxes ASC, name ASC;

-- name: GetPlanByName :one
SELECT name, max_running_sandboxes, project_rate_limit_per_min, user_rate_limit_per_min, created_at
FROM plans
WHERE name = $1;

-- name: GetProjectPlanByID :one
SELECT pl.name, pl.max_running_sandboxes, pl.project_rate_limit_per_min, pl.user_rate_limit_per_min, pl.created_at
FROM projects p
INNER JOIN plans pl ON pl.name = p.plan
WHERE p.id = $1;

-- name: ProjectExists :one
SELECT EXISTS(SELECT 1 FROM projects WHERE id = $1);

-- name: GetProjectMemberRole :one
SELECT role
FROM project_members
WHERE project_id = $1 AND user_id = $2;

-- name: UpdateProjectPlan :one
UPDATE projects
SET plan = $2
WHERE id = $1
RETURNING id, name, plan, created_at;

-- name: CountRunningSandboxes :one
SELECT COUNT(*)
FROM sandboxes
WHERE project_id = $1 AND status = 'running';

-- name: InsertSandbox :one
INSERT INTO sandboxes (id, project_id, created_by, status)
VALUES ($1, $2, $3, 'running')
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
