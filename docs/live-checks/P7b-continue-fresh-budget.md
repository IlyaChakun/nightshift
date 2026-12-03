# P7b — Continue gives an escalated task a fresh budget

Plan: [`docs/plan/phase-6/P7b-continue-fresh-budget.md`](../plan/phase-6/P7b-continue-fresh-budget.md). Checked on Postgres without a model: `TestContinueGivesAnEscalatedTaskAFreshBudget`.

Runs on the owner's Mac stable instance, on a tag that holds P7b, on `example-solo`.

1. Take a task that escalated with "the task budget is used up" (or wait for one) and press Continue.
2. In `book.budgets` of that task, `used_iterations` and `used_tokens` are 0 and `started_at` is the time of the press.
3. The next Builder round runs; the task does not escalate on its first red result after the press.

Where: model
Status: pending
