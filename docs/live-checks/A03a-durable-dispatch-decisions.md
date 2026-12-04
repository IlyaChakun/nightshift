# Required events during dispatch recovery

- What. [A03a](../plan/mvp-followups/A03a-durable-dispatch-decisions.md), from [audit #334](https://github.com/IlyaChakun/nightshift/pull/334).
- Run. On an isolated staging stack with a disposable database, refuse the write for a red Builder result and then for a Verifier pass that raises risk. Remove each fault and observe the next conductor ticks.
- Expect. The attempt remains unconsumed while the write fails. After recovery, the Builder return is counted once and the Verifier risk increase requires human review.
Where: ci
Status: passed 2026-12-03 in CI (job `stack`, checks A03a, PR #608): on the compose stack a CHECK constraint refused `builder.returned` while a patch touched a protected path; the conductor logged the constraint, the Builder job stayed unconsumed with no return counted; after the constraint was dropped the return was counted once and Builder ran a second time to `released`. The refused Verifier risk write is covered by `A03b` with a `return` verdict that raises the blast radius. Not covered: a `pass` verdict that raises risk (unit test `TestVerifierRaisedRadiusHoldsForAPerson`).
