-- name: LatestDeployments :many
-- The latest deployment on each environment of the tenants, for the read API (plan item E5).
SELECT DISTINCT ON (d.tenant, d.environment) d.tenant, d.environment, d.task_id, t.title, d.revision, d.previous, d.promoted_by, d.result, d.finished_at
FROM book.environment_deployments d
LEFT JOIN book.tasks t ON t.id = d.task_id
WHERE d.tenant = @tenant
ORDER BY d.tenant, d.environment, d.id DESC;

-- name: DeploymentThatBrought :one
-- The latest deployment that left a revision running on an environment: what runs there again
-- after a rollback to it. A failed first deploy (rollback_impossible) also left its revision running.
SELECT d.task_id, t.title, d.previous, d.promoted_by
FROM book.environment_deployments d
LEFT JOIN book.tasks t ON t.id = d.task_id
WHERE d.tenant = @tenant AND d.environment = @environment AND d.revision = @revision
  AND d.result IN ('released', 'rollback_impossible')
ORDER BY d.id DESC
LIMIT 1;

-- name: WaitingPromotions :many
-- The revisions that wait for a person before an environment, or that a person promoted and the
-- conductor has not finished.
SELECT w.environment, w.task_id, t.title, w.revision, w.state, w.created_at
FROM book.environment_waiting w
JOIN book.tasks t ON t.id = w.task_id
WHERE w.tenant = @tenant
ORDER BY w.created_at, w.id;

-- name: TaskPromotionWaits :many
-- The environment each released task of the tenant waits before for a person's Promote: the task
-- of a waiting revision and the earlier tasks it carries, the newest wait of a task when it has
-- more than one. A task the flow took back (rolled back, building again) waits for no Promote.
-- carrier is the task of the waiting revision: the task itself, or the later task whose card
-- the owner decides on.
SELECT DISTINCT ON (x.task_id) x.task_id::bigint AS task_id, x.environment, x.carrier::bigint AS carrier
FROM (
    SELECT unnest(array_prepend(w.task_id, w.includes)) AS task_id, w.environment, w.id, w.task_id AS carrier
    FROM book.environment_waiting w
    WHERE w.tenant = @tenant AND w.state = 'waiting'
) x
JOIN book.tasks t ON t.id = x.task_id AND t.state = 'released'
ORDER BY x.task_id, x.id DESC;
