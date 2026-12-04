# Continue gives an escalated task a fresh budget

State: done

Source: known defect found live on 2026-11-29 (daily retros 2026-11-30 to 2026-12-02): after "Continue with a fresh budget" the task escalated again on its next return, because only the in-memory flag was cleared and `book.budgets` kept the spent usage.

What was done: `flow.Mover` resets the usage and the clock of `book.budgets` (query `ResetBudget`, limits unchanged) in the same transaction as a Continue or Revisit from `escalated`.

Check: `TestContinueGivesAnEscalatedTaskAFreshBudget` (T2, Postgres; fails without the fix). Live: [`P7b-continue-fresh-budget.md`](../../live-checks/P7b-continue-fresh-budget.md).
