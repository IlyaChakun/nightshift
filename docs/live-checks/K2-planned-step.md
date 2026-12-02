# A planned step reaches the spec card after one Lead job

Plan: `docs/plan/knowledge/README.md`, item K2a; ADR 0031. Runs on the owner's Mac stable instance, on a tag that holds K2a, on the next market-brain step.

1. In the tenant repository, list the plan file in `.nightshift/project.yaml` under `plan.cards` (with `plan.labels` if the plan is in Russian), in one owner-merged pull request.
2. Post the step in the tenant's channel as `#<card id>`.
3. Count Lead jobs before the spec card: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT count(*) FROM book.jobs WHERE task_id = <id> AND role = 'lead'"`.

Expect: one `plan.cards` event on the task, one Lead job (two at most, after one soft send-back), and a spec card that says "From plan card" and carries every card criterion. Not proven on fakes: how a real Lead follows card mode, and how real cards parse.

Status: pending
