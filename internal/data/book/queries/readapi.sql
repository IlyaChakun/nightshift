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
