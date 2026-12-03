# A finished task is found by words of its result

Plan: `docs/plan/knowledge/README.md`, item K3; design section 13. Runs on the owner's Mac stable instance, on a tag that holds K3.

1. After the upgrade, let the conductor run for a few minutes: the outcome sweep writes the outcomes of tasks that ended before, 20 per tenant once a minute, newest first.
2. Count them: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT tenant, count(*) FROM book.documents WHERE kind = 'task_outcome' AND status = 'active' GROUP BY tenant"`.
3. In the market-brain channel, send `/ns search` with words of task 1037's result, such as words of its pull request title.

Expect: one active outcome per ended task; the chat answer lists `[task_outcome]` with `task:1037`. Not proven on fakes: real event payloads of old tasks, and how long the backfill takes.

Where: ci
Status: passed 2026-12-03 in CI (job `stack`, checks K3, head 9e685d1, PR #601): the sweep wrote one active outcome for the finished task and `nightshift search --kind task_outcome` found it as `task:<id>`. Not covered: the backfill of old tasks such as 1037 and its duration (Mac, stays pending).
