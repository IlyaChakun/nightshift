-- name: LatestDeployments :many
-- The latest deployment on each environment of the tenants, for the read API (plan item E5).
SELECT DISTINCT ON (d.tenant, d.environment) d.tenant, d.environment, d.task_id, t.title, d.revision, d.previous, d.promoted_by, d.result, d.finished_at
FROM book.environment_deployments d
LEFT JOIN book.tasks t ON t.id = d.task_id
WHERE d.tenant = @tenant
ORDER BY d.tenant, d.environment, d.id DESC;

-- name: LatestReleases :many
-- The latest deployment that held on each environment: what runs there after a rollback.
SELECT DISTINCT ON (d.tenant, d.environment) d.environment, d.task_id, t.title, d.revision, d.previous, d.promoted_by, d.finished_at
FROM book.environment_deployments d
LEFT JOIN book.tasks t ON t.id = d.task_id
WHERE d.tenant = @tenant AND d.result = 'released'
ORDER BY d.tenant, d.environment, d.id DESC;

-- name: WaitingPromotions :many
-- The revisions that wait for a person before an environment.
SELECT w.environment, w.task_id, t.title, w.revision, w.created_at
FROM book.environment_waiting w
JOIN book.tasks t ON t.id = w.task_id
WHERE w.tenant = @tenant
ORDER BY w.created_at;
