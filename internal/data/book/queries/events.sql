-- name: AppendEvent :one
INSERT INTO book.events (tenant, task_id, kind, actor, payload, trace_id)
VALUES (@tenant, @task_id, @kind, @actor, @payload, @trace_id)
RETURNING id;

-- name: ListTaskEvents :many
SELECT * FROM book.events WHERE task_id = @task_id ORDER BY id;

-- RecordDecision returns no row when the same decision was already recorded (idempotent).
-- name: RecordDecision :one
INSERT INTO book.decisions (task_id, kind, sha, actor, card_version, reason)
VALUES (@task_id, @kind, @sha, @actor, @card_version, @reason)
ON CONFLICT ON CONSTRAINT decisions_once DO NOTHING
RETURNING id;

-- name: ListDecisions :many
SELECT * FROM book.decisions WHERE task_id = @task_id ORDER BY id;

-- AppendJobEvent records an event of a job's consumption once: a repeat with the same job and
-- kind writes nothing and returns 0 rows.
-- name: AppendJobEvent :execrows
INSERT INTO book.events (tenant, task_id, kind, actor, payload, job_id)
VALUES (@tenant, @task_id, @kind, @actor, @payload, @job_id)
ON CONFLICT (job_id, kind) WHERE job_id IS NOT NULL DO NOTHING;

-- LatestEventID is the newest event of any tenant, where the ticker starts to watch the book.
-- name: LatestEventID :one
SELECT coalesce(max(id), 0)::bigint FROM book.events;

-- EventsSince reads only the events after a known id: the newest id, and whether one of them is a
-- person's event of the tenant. The ticker starts a pass on it. The conductor's own actors and the
-- worker's progress events do not count: they would only spend the ticker's quick passes.
-- name: EventsSince :one
SELECT coalesce(max(id), @after::bigint)::bigint AS latest,
       coalesce(bool_or(tenant = @tenant AND actor NOT LIKE 'worker:%' AND actor NOT LIKE 'system:%'
                        AND actor NOT IN ('system', 'nightshift', 'health', 'lead', 'builder', 'verifier', 'reader')), false)::bool AS mine
FROM book.events WHERE id > @after::bigint;
