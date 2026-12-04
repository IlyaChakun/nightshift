-- name: StartDeployStep :one
-- Starting a step again after a restart keeps a finished step as it is.
INSERT INTO book.deploy_steps (tenant, task_id, step)
VALUES (@tenant, @task_id, @step)
ON CONFLICT (task_id, step) DO UPDATE SET step = excluded.step
RETURNING *;

-- name: FinishDeployStep :exec
UPDATE book.deploy_steps
SET state = 'done', revision = @revision, previous = @previous, ok = @ok, detail = @detail, finished_at = now()
WHERE task_id = @task_id AND step = @step;

-- name: ClearDeploySteps :exec
-- A new preview of the same task starts from nothing; the release steps stay for the audit.
DELETE FROM book.deploy_steps WHERE task_id = @task_id AND step IN ('up', 'smoke');

-- name: ResetDeployStep :exec
-- A step that belonged to another revision runs again.
DELETE FROM book.deploy_steps WHERE task_id = @task_id AND step = @step;

-- name: ListTasksWithStalePreview :many
-- Tasks in a state that needs no preview and that still have one on record: the conductor tears
-- each down.
SELECT t.* FROM book.tasks t
WHERE t.tenant = @tenant AND t.state = ANY(@states::text[])
  AND EXISTS (SELECT 1 FROM book.deploy_steps s WHERE s.task_id = t.id AND s.step = 'up')
ORDER BY t.id;

-- name: CountLivePreviews :one
-- Previews of the tenant that may still run, whatever their task's state (a teardown clears the
-- rows, so a preview counts until it is gone), and whether the asking task has one.
SELECT count(DISTINCT task_id) FILTER (WHERE task_id <> @task_id)::bigint AS others,
       coalesce(bool_or(task_id = @task_id), false)::boolean AS own
FROM book.deploy_steps
WHERE tenant = @tenant AND step = 'up';

-- name: ListTasksWithIdlePreview :many
-- Tasks that wait after acceptance (human review, handed off, ready, merging) and whose preview
-- was accepted before the cutoff: the conductor tears each down (design section 7, "Capacity").
-- The clock starts at the task's last move out of acceptance or into human_review, so a person
-- asked late (the train sends a task back for review) still gets the whole time; a task that
-- reached a waiting state another way counts from the time its preview came up.
SELECT t.* FROM book.tasks t
JOIN book.deploy_steps s ON s.task_id = t.id AND s.step = 'up'
WHERE t.tenant = @tenant AND t.state = ANY(@states::text[])
  AND coalesce(
        (SELECT max(e.created_at) FROM book.events e
         WHERE e.task_id = t.id AND e.kind = 'task.moved' AND (e.payload->>'from' = 'acceptance' OR e.payload->>'to' = 'human_review')),
        s.finished_at, s.started_at) < @accepted_before::timestamptz
ORDER BY t.id;

-- name: GetDeployStep :one
-- One journal row, read without starting the step: what a release or rollback recorded.
SELECT * FROM book.deploy_steps WHERE task_id = @task_id AND step = @step;

-- name: GetRollbackStep :one
-- The latest rollback of a task, on the single target or on a named environment: what a card
-- about the rollback names as the cause and the revision live again.
SELECT state, revision, previous, detail FROM (
    SELECT s.state, s.revision, s.previous, s.detail, s.finished_at, s.id FROM book.deploy_steps s WHERE s.task_id = sqlc.arg(task_id)::bigint AND s.step = 'rollback'
    UNION ALL
    SELECT e.state, e.revision, e.previous, e.detail, e.finished_at, e.id FROM book.deploy_env_steps e WHERE e.task_id = sqlc.arg(task_id)::bigint AND e.step = 'rollback'
) r
ORDER BY finished_at DESC NULLS LAST, id DESC
LIMIT 1;

-- name: RecordDeployment :exec
-- The result of a release on one environment; a repeat after a restart changes nothing.
INSERT INTO book.deployments (tenant, environment, task_id, revision, previous, decision, result, detail, started_at)
VALUES (@tenant, @environment, @task_id, @revision, @previous, @decision, @result, @detail, @started_at)
ON CONFLICT ON CONSTRAINT deployments_once DO NOTHING;

-- name: StartDeployEnvStep :one
-- A release step on a named environment; as StartDeployStep, a finished step stays as it is.
INSERT INTO book.deploy_env_steps (tenant, task_id, environment, step)
VALUES (@tenant, @task_id, @environment, @step)
ON CONFLICT (task_id, environment, step) DO UPDATE SET step = excluded.step
RETURNING *;

-- name: FinishDeployEnvStep :exec
UPDATE book.deploy_env_steps
SET state = 'done', revision = @revision, previous = @previous, ok = @ok, detail = @detail, finished_at = now()
WHERE task_id = @task_id AND environment = @environment AND step = @step;

-- name: ResetDeployEnvStep :exec
DELETE FROM book.deploy_env_steps WHERE task_id = @task_id AND environment = @environment AND step = @step;

-- name: LastDeployment :one
-- The latest result on one environment: promotion goes on there by itself only after a release
-- that held (design section 17, "Environments and promotion").
SELECT result, task_id, revision FROM book.deployments
WHERE tenant = @tenant AND environment = @environment
ORDER BY id DESC
LIMIT 1;

-- name: SupersedePromotions :many
-- A newer revision of the same repository stopped before the environment: the waiting or held
-- promotions there give way to it, and their tasks go along (plan item E3b).
UPDATE book.promotions p
SET state = 'superseded'
FROM book.tasks t, book.tasks mine
WHERE p.task_id = t.id AND mine.id = @task_id
  AND p.tenant = @tenant AND p.environment = @environment
  AND t.repo = mine.repo
  AND p.state IN ('waiting', 'held')
  AND NOT (p.task_id = @task_id AND p.revision = @revision)
RETURNING p.task_id, p.includes;

-- name: AddPromotion :one
-- A revision waits for a person before an environment; a repeat after a restart returns the row
-- as it is.
INSERT INTO book.promotions (tenant, environment, task_id, revision, includes, released)
VALUES (@tenant, @environment, @task_id, @revision, @includes, @released)
ON CONFLICT ON CONSTRAINT promotions_once DO UPDATE SET tenant = excluded.tenant
RETURNING *;

-- name: DecidePromotion :one
-- A person's click on a waiting promotion: promote or held. No row when the card is stale.
UPDATE book.promotions
SET state = @state, decision = @decision, decided_at = now()
WHERE id = @id AND tenant = @tenant AND task_id = @task_id AND state = 'waiting'
RETURNING *;

-- name: WaitingPromotion :one
-- The promotion a task's card waits on, for a click that names no card.
SELECT * FROM book.promotions
WHERE tenant = @tenant AND task_id = @task_id AND state = 'waiting'
ORDER BY id DESC
LIMIT 1;

-- name: PromotionsToRun :many
-- Promotions a person pressed, oldest first, with the repository that deploys them. After a
-- refused attempt the next waits two minutes per attempt so far.
SELECT p.*, t.repo FROM book.promotions p
JOIN book.tasks t ON t.id = p.task_id
WHERE p.tenant = @tenant AND p.state = 'promote'
  AND (p.attempted_at IS NULL OR p.attempted_at < now() - make_interval(mins => 2 * p.attempts))
ORDER BY p.id;

-- name: FinishPromotion :exec
UPDATE book.promotions SET state = 'done' WHERE id = @id AND state = 'promote';

-- name: PromotionAttempt :one
-- A promoted release that could not finish on the platform: one more attempt.
UPDATE book.promotions SET attempts = attempts + 1, attempted_at = now() WHERE id = @id AND state = 'promote' RETURNING attempts;

-- name: RetryPromotion :exec
-- A promoted release that the platform refused too often waits for a person's Promote again.
UPDATE book.promotions SET state = 'waiting', attempts = 0, attempted_at = NULL, decision = NULL, decided_at = NULL
WHERE id = @id AND state = 'promote';

-- name: DeployFailureSeen :one
-- Whether a task was already opened for this failed deploy.
SELECT EXISTS (
    SELECT 1 FROM book.deploy_failures WHERE tenant = @tenant AND environment = @environment AND revision = @revision
);

-- name: AddDeployFailure :exec
INSERT INTO book.deploy_failures (tenant, environment, revision, task_id, kind, followup_id)
VALUES (@tenant, @environment, @revision, @task_id, @kind, @followup_id);
