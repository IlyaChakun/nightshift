-- The read API of the web UI (ADR 0035) reads these through the SELECT-only role readapi_ro.

-- RunningJobs are the jobs a worker holds now: the role, the task and since when.
-- name: RunningJobs :many
SELECT j.role, j.task_id, t.title, coalesce(j.started_at, j.created_at)::timestamptz AS since
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = @tenant AND j.state = 'running'
ORDER BY since;

-- QueueStats is how many jobs wait for a worker and since when the oldest waits.
-- name: QueueStats :one
SELECT count(*)::bigint AS queued, min(j.created_at)::timestamptz AS oldest
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = @tenant AND j.state = 'queued';

-- LastJobActivity is when a worker last started or finished a job of the tenant: the worker's
-- heartbeat as the book records it.
-- name: LastJobActivity :one
SELECT max(greatest(j.created_at, coalesce(j.started_at, j.created_at), coalesce(j.finished_at, j.created_at)))::timestamptz AS at
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = @tenant;

-- LastOwnerMessage is when the owner last wrote to the factory in the tenant's chat or door.
-- name: LastOwnerMessage :one
SELECT max(created_at)::timestamptz AS at FROM book.events WHERE tenant = @tenant AND kind = 'owner_message';

-- ListDocumentsByKind lists the newest documents of a kind that the door reader may see:
-- the tenant's own and, for lessons, the factory scope's.
-- name: ListDocumentsByKind :many
SELECT id, kind, title, body, source_url, status, coalesce(quoted_at, created_at)::timestamptz AS at
FROM book.documents
WHERE tenant = ANY(@tenants::text[]) AND kind = @kind AND visibility = 'all' AND status <> 'superseded'
ORDER BY created_at DESC, id DESC
LIMIT @max_rows;

-- ListEventsPage is one page of a tenant's events, newest first, keyset on id: before is the
-- last id of the previous page (0 for the first), task 0 means any task, no patterns any kind.
-- quiet leaves out a worker's inner steps and the context handed to a job.
-- name: ListEventsPage :many
SELECT * FROM book.events
WHERE tenant = @tenant AND (@before::bigint = 0 OR id < @before) AND (@task::bigint = 0 OR task_id = @task)
  AND (coalesce(cardinality(@patterns::text[]), 0) = 0 OR kind LIKE ANY(@patterns::text[]))
  AND (NOT @quiet::boolean OR (kind NOT LIKE 'worker.%' AND kind NOT LIKE 'context.%'))
ORDER BY id DESC
LIMIT @max_rows;

-- TaskTitles names the tasks of a tenant by id.
-- name: TaskTitles :many
SELECT id, title FROM book.tasks WHERE tenant = @tenant AND id = ANY(@ids::bigint[]);

-- SpendByDay is the cost of jobs that ended in the window, per UTC day, for the given tenants.
-- name: SpendByDay :many
SELECT (j.finished_at AT TIME ZONE 'UTC')::date AS name,
       coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost,
       coalesce(sum(coalesce((j.usage->>'input_tokens')::bigint, 0) + coalesce((j.usage->>'output_tokens')::bigint, 0)), 0)::bigint AS tokens,
       count(*)::bigint AS jobs
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = ANY(@tenants::text[]) AND j.finished_at >= @since
GROUP BY 1 ORDER BY 1;

-- SpendByRole is the same per role.
-- name: SpendByRole :many
SELECT j.role::text AS name,
       coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost,
       coalesce(sum(coalesce((j.usage->>'input_tokens')::bigint, 0) + coalesce((j.usage->>'output_tokens')::bigint, 0)), 0)::bigint AS tokens,
       count(*)::bigint AS jobs
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = ANY(@tenants::text[]) AND j.finished_at >= @since
GROUP BY 1 ORDER BY cost DESC;

-- SpendByModel is the same per model the harness reported.
-- name: SpendByModel :many
SELECT coalesce(nullif(j.usage->>'model', ''), 'unknown')::text AS name,
       coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost,
       coalesce(sum(coalesce((j.usage->>'input_tokens')::bigint, 0) + coalesce((j.usage->>'output_tokens')::bigint, 0)), 0)::bigint AS tokens,
       count(*)::bigint AS jobs
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = ANY(@tenants::text[]) AND j.finished_at >= @since
GROUP BY 1 ORDER BY cost DESC;

-- SpendByTenant is the same per tenant.
-- name: SpendByTenant :many
SELECT t.tenant::text AS name,
       coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost,
       coalesce(sum(coalesce((j.usage->>'input_tokens')::bigint, 0) + coalesce((j.usage->>'output_tokens')::bigint, 0)), 0)::bigint AS tokens,
       count(*)::bigint AS jobs
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = ANY(@tenants::text[]) AND j.finished_at >= @since
GROUP BY 1 ORDER BY cost DESC;

-- SpendByTask is the twenty dearest tasks.
-- name: SpendByTask :many
SELECT t.id, t.tenant, t.title,
       coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost,
       coalesce(sum(coalesce((j.usage->>'input_tokens')::bigint, 0) + coalesce((j.usage->>'output_tokens')::bigint, 0)), 0)::bigint AS tokens,
       count(*)::bigint AS jobs
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = ANY(@tenants::text[]) AND j.finished_at >= @since
GROUP BY t.id, t.tenant, t.title ORDER BY cost DESC LIMIT 20;

-- SpendOnTasks is the median cost of a task that shipped (released or merged by the team) and
-- what tasks that were canceled, rejected or rolled back cost, for jobs that ended in the window.
-- name: SpendOnTasks :one
WITH c AS (
    SELECT t.id, t.state, coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost,
           EXISTS (SELECT 1 FROM book.events e WHERE e.task_id = t.id AND e.kind = 'task.moved'
                   AND e.payload->>'to' IN ('released', 'merged_by_team')) AS shipped
    FROM book.tasks t JOIN book.jobs j ON j.task_id = t.id
    WHERE t.tenant = ANY(@tenants::text[]) AND j.finished_at >= @since
    GROUP BY t.id, t.state
)
SELECT coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY cost) FILTER (WHERE shipped), 0)::float8 AS median_shipped,
       (count(*) FILTER (WHERE shipped))::bigint AS shipped_tasks,
       coalesce(sum(cost) FILTER (WHERE NOT shipped AND state IN ('canceled', 'rejected', 'rolled_back')), 0)::float8 AS lost_cost,
       (count(*) FILTER (WHERE NOT shipped AND state IN ('canceled', 'rejected', 'rolled_back')))::bigint AS lost_tasks
FROM c;

-- FindingsByRule counts the findings recorded per rule since a time, for the given tenants.
-- name: FindingsByRule :many
SELECT rule_id, count(*)::bigint AS findings
FROM book.findings
WHERE tenant = ANY(@tenants::text[]) AND created_at >= @since
GROUP BY rule_id ORDER BY findings DESC, rule_id;

-- SpendByProvider is the same per provider, so a subscription's price estimate can be told from a charge.
-- name: SpendByProvider :many
SELECT j.provider::text AS name,
       coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost,
       coalesce(sum(coalesce((j.usage->>'input_tokens')::bigint, 0) + coalesce((j.usage->>'output_tokens')::bigint, 0)), 0)::bigint AS tokens,
       count(*)::bigint AS jobs
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = ANY(@tenants::text[]) AND j.finished_at >= @since
GROUP BY 1 ORDER BY cost DESC;

-- TaskTotals adds up one task's jobs: runs, cost and the span from the first start to the last finish.
-- name: TaskTotals :one
SELECT count(*)::bigint AS runs,
       coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost,
       min(j.started_at)::timestamptz AS first_start,
       max(j.finished_at)::timestamptz AS last_finish
FROM book.jobs j
WHERE j.task_id = @task_id;

-- ListChatThreads is a tenant's tasks as the Chat screen's threads, newest message first: the
-- time of the owner's last words or the last chat card, or the task's creation without either.
-- name: ListChatThreads :many
SELECT t.id, t.title, t.state, t.repo, t.updated_at,
    COALESCE(GREATEST(
        (SELECT max(e.created_at) FROM book.events e
            WHERE e.task_id = t.id AND e.kind IN ('task_created', 'owner_message')),
        (SELECT max(o.created_at) FROM book.outbox o
            WHERE o.task_id = t.id AND o.target = 'chat')), t.created_at)::timestamptz AS last_at,
    EXISTS (SELECT 1 FROM book.environment_waiting w
        WHERE w.task_id = t.id AND w.state = 'waiting')::boolean AS promotion_waits
FROM book.tasks t
WHERE t.tenant = @tenant
ORDER BY last_at DESC, t.id DESC
LIMIT @max_rows;

-- ChatPromotion is the promotion a card decides, while it waits, is held or runs; no row once it
-- was superseded or finished. The Chat screen offers its buttons only while it waits, and never for
-- a production environment.
-- name: ChatPromotion :one
SELECT environment, state FROM book.environment_waiting WHERE id = @id AND tenant = @tenant;

-- ListTenantChatCards is the tenant's own chat messages, newest first: cards without a task, such
-- as the morning digest and the welcome, whatever the chat adapter.
-- name: ListTenantChatCards :many
SELECT id, payload, created_at FROM book.outbox
WHERE tenant = @tenant AND task_id IS NULL AND target = 'chat' AND NOT (payload ? 'slot')
ORDER BY id DESC
LIMIT @max_rows;
