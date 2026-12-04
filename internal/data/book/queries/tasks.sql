-- name: CreateTask :one
INSERT INTO book.tasks (tenant, repo, title, thread_ref)
VALUES (@tenant, @repo, @title, @thread_ref)
RETURNING *;

-- name: GetTask :one
SELECT * FROM book.tasks WHERE id = @id;

-- name: LockTask :one
SELECT * FROM book.tasks WHERE id = @id FOR NO KEY UPDATE;

-- ListActiveTasks is what the conductor looks at each tick.
-- name: ListActiveTasks :many
SELECT * FROM book.tasks WHERE tenant = @tenant AND state = ANY(@states::text[]) ORDER BY priority DESC, id;

-- name: ListTasksByState :many
SELECT * FROM book.tasks WHERE tenant = @tenant AND state = @state ORDER BY id;

-- TransitionTask is the compare-and-set of design section 7: it changes the task only if
-- state, version and head_sha are still what the caller read. No row means a lost race.
-- name: TransitionTask :one
UPDATE book.tasks
SET state = @to_state, version = version + 1, head_sha = @new_head_sha, returns = @new_returns, updated_at = now()
WHERE id = @id
  AND state = @from_state
  AND version = @version
  AND head_sha IS NOT DISTINCT FROM @head_sha
RETURNING *;

-- name: CreateBudget :exec
INSERT INTO book.budgets (task_id, max_iterations, max_tokens, max_duration)
VALUES (@task_id, @max_iterations, @max_tokens, @max_duration);

-- name: GetBudget :one
SELECT * FROM book.budgets WHERE task_id = @task_id;

-- name: SpendBudget :one
UPDATE book.budgets
SET used_iterations = used_iterations + @iterations, used_tokens = used_tokens + @tokens
WHERE task_id = @task_id
RETURNING *;

-- ResetBudget gives an escalated task a fresh budget when a person continues or revisits it:
-- the limits stay, the usage and the clock start again.
-- name: ResetBudget :exec
UPDATE book.budgets SET used_iterations = 0, used_tokens = 0, started_at = now() WHERE task_id = @task_id;

-- GetTaskByThread finds the task a chat thread belongs to.
-- name: GetTaskByThread :one
SELECT * FROM book.tasks WHERE tenant = @tenant AND thread_ref = @thread_ref ORDER BY id LIMIT 1;

-- AdoptTaskThread records the thread that a task's first card started, while the task still
-- holds the channel-only reference it was created with (doors.IdeaThread).
-- name: AdoptTaskThread :execrows
UPDATE book.tasks SET thread_ref = @thread_ref
WHERE tenant = @tenant AND id = @id AND thread_ref = @pending;

-- GiveTaskThread gives a task without a chat thread (one added from the terminal or made from a
-- health finding) the reference a door idea gets (doors.IdeaThread), when the owner decides on it
-- through a door: the reply and Lead's next cards need a thread, and the first card adopts it.
-- name: GiveTaskThread :execrows
UPDATE book.tasks SET thread_ref = @thread_ref
WHERE tenant = @tenant AND id = @id AND thread_ref IS NULL;

-- name: SetTaskPR :exec
UPDATE book.tasks SET pr_number = @pr_number WHERE id = @id;

-- CreateQueuedTask adds a task the owner puts straight into the queue (`nightshift task add`),
-- without a chat thread or a spec.
-- name: CreateQueuedTask :one
INSERT INTO book.tasks (tenant, repo, title, state, not_before, priority, allow_fallback)
VALUES (@tenant, @repo, @title, 'queued', @not_before, @priority, @allow_fallback)
RETURNING *;

-- CreateSpecTask adds one task of an approved spec. It shares the chat thread of the spec's
-- first task, so its messages reach the owner in the same place.
-- name: CreateSpecTask :one
INSERT INTO book.tasks (tenant, repo, title, state, thread_ref, priority, not_before, allow_fallback)
VALUES (@tenant, @repo, @title, 'queued', @thread_ref, @priority, @not_before, @allow_fallback)
RETURNING *;

-- name: SetSpecTask :exec
UPDATE book.tasks SET title = @title, priority = @priority, not_before = @not_before WHERE id = @id;

-- name: AddTaskDep :exec
INSERT INTO book.task_deps (task_id, depends_on) VALUES (@task_id, @depends_on)
ON CONFLICT DO NOTHING;

-- TaskDepStates is the state of every task the given task waits for.
-- name: TaskDepStates :many
SELECT d.id, d.state FROM book.task_deps x JOIN book.tasks d ON d.id = x.depends_on
WHERE x.task_id = @task_id ORDER BY d.id;

-- DropTaskDeps removes the listed dependencies of a task, after the owner decided to go on
-- without them.
-- name: DropTaskDeps :exec
DELETE FROM book.task_deps WHERE task_id = @task_id AND depends_on = ANY(@depends_on::bigint[]);

-- ListUnaskedEscalations are the tenant's tasks that reached `escalated` since @since and whose
-- "Decision needed" card (outbox key escalated:<id>:<version>) was never queued.
-- name: ListUnaskedEscalations :many
SELECT t.* FROM book.tasks t
WHERE t.tenant = @tenant AND t.state = 'escalated' AND t.updated_at >= @since
  AND NOT EXISTS (SELECT 1 FROM book.outbox o WHERE o.idempotency_key = 'escalated:' || t.id || ':' || t.version)
ORDER BY t.id;

-- name: ListCanceledTasksWithPR :many
-- Tasks of the tenant canceled in Nightshift (the cancel event, not a pull request closed on the
-- code host) since @since, that had a pull request the conductor has not dealt with yet: it
-- closes the ones still open.
SELECT t.* FROM book.tasks t
WHERE t.tenant = @tenant AND t.state = 'canceled' AND t.pr_number IS NOT NULL
  AND t.updated_at >= @since
  AND EXISTS (SELECT 1 FROM book.events e WHERE e.task_id = t.id AND e.kind = 'task.moved'
              AND e.payload->>'to' = 'canceled' AND e.payload->>'event' = 'cancel')
  AND NOT EXISTS (SELECT 1 FROM book.events e WHERE e.task_id = t.id AND e.kind = 'pr.closed_on_cancel')
ORDER BY t.id;
