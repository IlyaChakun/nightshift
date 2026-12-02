-- name: CountTasksByState :many
SELECT state, count(*)::bigint AS tasks FROM book.tasks WHERE tenant = @tenant GROUP BY state;

-- CountFinishedSince counts tasks that reached an end state in the window.
-- name: CountFinishedSince :one
SELECT count(DISTINCT task_id)::bigint FROM book.events
WHERE tenant = @tenant AND kind = 'task.moved' AND created_at >= @since
  AND payload->>'to' IN ('released', 'merged_by_team', 'handed_off');

-- MergeStats are the two numbers of the summary: how many merged tasks never got a
-- "request changes", and the median time from creation to the merge.
-- name: MergeStats :one
WITH done AS (
    SELECT e.task_id, min(e.created_at) AS at FROM book.events e
    WHERE e.tenant = @tenant AND e.kind = 'task.moved' AND e.payload->>'to' IN ('released', 'merged_by_team')
    GROUP BY e.task_id
)
SELECT count(*)::bigint AS merged,
       count(*) FILTER (WHERE NOT EXISTS (
           SELECT 1 FROM book.events r
           WHERE r.task_id = done.task_id AND r.kind = 'task.moved' AND r.payload->>'event' = 'request_changes'
       ))::bigint AS without_changes,
       coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM done.at - t.created_at)), 0)::float8 AS median_seconds
FROM done JOIN book.tasks t ON t.id = done.task_id;

-- ProviderJobsSince counts the tenant's jobs that ended in the window, by provider and by
-- whether they hit a limit; the summary reports limit hits and the work done on fallback providers.
-- name: ProviderJobsSince :many
SELECT j.provider, (j.exit_reason = 'rate_limit')::boolean AS limited, count(*)::bigint AS jobs
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = @tenant AND j.finished_at >= @since AND j.exit_reason IN ('done', 'rate_limit')
GROUP BY j.provider, limited
ORDER BY j.provider, limited;

-- DecisionsSince lists the moves of tasks that are decisions (a person's or the factory's
-- own: approve, reject, merge, hand off, cancel, budget), for the morning digest.
-- name: DecisionsSince :many
SELECT e.task_id, t.title, e.actor, e.created_at,
       (e.payload->>'event')::text AS event, (e.payload->>'from')::text AS from_state, (e.payload->>'to')::text AS to_state
FROM book.events e JOIN book.tasks t ON t.id = e.task_id
WHERE e.tenant = @tenant AND e.kind = 'task.moved' AND e.created_at >= @since
  AND e.payload->>'event' IN ('approve', 'reject', 'request_changes', 'merge', 'hand_off', 'team_merged',
                              'pr_closed', 'merged_outside', 'closed_outside', 'cancel', 'block_decided', 'budget_exhausted', 'job_failed', 'escalate', 'rollback')
ORDER BY e.id;

-- FactoryPullRequests lists the pull requests of the tenant's tasks that the Verifier passed: a
-- task's own once it is past review (and not escalated, canceled or rejected, whose pull request
-- a person may still merge unreviewed), a released one a rollback took from its task (event
-- `pr.reverted`, note "<number>") and the reverts the factory opened (event `revert.opened`,
-- note "<number> <commit>").
-- name: FactoryPullRequests :many
SELECT repo, pr_number::int AS number FROM book.tasks
WHERE book.tasks.tenant = @tenant AND pr_number IS NOT NULL
  AND state IN ('preview', 'acceptance', 'human_review', 'ready', 'merging', 'released', 'rolled_back', 'merged_by_team', 'handed_off')
UNION
SELECT t.repo, split_part(e.payload->>'note', ' ', 1)::int AS number
FROM book.events e JOIN book.tasks t ON t.id = e.task_id
WHERE e.tenant = @tenant AND e.kind IN ('revert.opened', 'pr.reverted') AND e.payload->>'note' ~ '^[0-9]{1,9}( |$)';

-- LatestDigest is the newest morning digest delivered to the tenant's owner (key
-- digest:<tenant>:<day>, or a resend), as the owner received it; the remote door reads it instead
-- of asking the code host.
-- name: LatestDigest :one
SELECT coalesce(payload->>'text', '')::text AS text, created_at FROM book.outbox
WHERE tenant = @tenant AND target = 'chat' AND status = 'sent'
  AND (idempotency_key LIKE 'digest:%' OR idempotency_key LIKE 'digest-resend:%')
ORDER BY id DESC
LIMIT 1;

-- UsageSince counts the tenant's work in the window: tasks created and ended, jobs ended, their
-- tokens and cost, and the jobs that stopped on a model limit. The numbers behind Grafana.
-- name: UsageSince :one
SELECT
  (SELECT count(*) FROM book.tasks t WHERE t.tenant = @tenant AND t.created_at >= @since)::bigint AS tasks_created,
  (SELECT count(DISTINCT e.task_id) FROM book.events e
   WHERE e.tenant = @tenant AND e.kind = 'task.moved' AND e.created_at >= @since
     AND e.payload->>'to' IN ('released', 'merged_by_team', 'handed_off'))::bigint AS tasks_finished,
  count(j.id)::bigint AS jobs,
  coalesce(sum(coalesce((j.usage->>'input_tokens')::bigint, 0) + coalesce((j.usage->>'output_tokens')::bigint, 0)), 0)::bigint AS tokens,
  coalesce(sum((j.usage->>'cost_usd')::numeric), 0)::float8 AS cost_usd,
  (count(j.id) FILTER (WHERE j.exit_reason = 'rate_limit'))::bigint AS limit_hits,
  coalesce(sum(coalesce((j.usage->>'cache_read_tokens')::bigint, 0)), 0)::bigint AS cache_read_tokens
FROM book.jobs j JOIN book.tasks t ON t.id = j.task_id
WHERE t.tenant = @tenant AND j.finished_at >= @since;

-- ListRecentTasks is the tenant's tasks that changed since a time, newest first: what the remote
-- door's `recent` tool shows, finished ones included.
-- name: ListRecentTasks :many
SELECT id, title, state, repo, pr_number, created_at, updated_at FROM book.tasks
WHERE tenant = @tenant AND updated_at >= @since
ORDER BY updated_at DESC, id DESC
LIMIT @max_rows;

-- LeadCardEvents lists, for each task that showed a spec card in the window, the card events
-- (`lead.spec`) and the moves after the first of them, oldest first. The summary walks them to say
-- which cards were clean (N20).
-- name: LeadCardEvents :many
SELECT e.task_id, e.kind, e.created_at,
       coalesce(e.payload->>'event', '')::text AS move_event, coalesce(e.payload->>'to', '')::text AS to_state
FROM book.events e
WHERE e.tenant = @tenant AND e.kind IN ('lead.spec', 'task.moved')
  AND e.task_id IN (SELECT s.task_id FROM book.events s
                    WHERE s.tenant = @tenant AND s.kind = 'lead.spec' AND s.created_at >= @since)
ORDER BY e.task_id, e.id;

-- LeadJobStats counts the Lead jobs queued in the window and the checks that sent a reply back
-- (`lead.rejected`, a coverage miss is soft) or ended a job without a reply (`lead.failed`).
-- name: LeadJobStats :one
SELECT
  (SELECT count(*) FROM book.jobs j WHERE j.tenant = @tenant AND j.role = 'lead' AND j.created_at >= @since)::bigint AS jobs,
  (SELECT count(*) FROM book.events e WHERE e.tenant = @tenant AND e.kind = 'lead.rejected' AND e.created_at >= @since
     AND coalesce(e.payload->>'soft', 'false') <> 'true')::bigint AS rejected_hard,
  (SELECT count(*) FROM book.events e WHERE e.tenant = @tenant AND e.kind = 'lead.rejected' AND e.created_at >= @since
     AND coalesce(e.payload->>'soft', 'false') = 'true')::bigint AS rejected_soft,
  (SELECT count(*) FROM book.events e WHERE e.tenant = @tenant AND e.kind = 'lead.failed' AND e.created_at >= @since)::bigint AS failed;
