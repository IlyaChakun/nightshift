# Recover an interrupted Verifier verdict

- What. [A03b](../plan/mvp-followups/A03b-atomic-verdict.md), from [audit #334](https://github.com/IlyaChakun/nightshift/pull/334).
- Run. On an isolated staging stack with a disposable book, refuse the review transition for a completed Verifier return with findings and raised risk. Remove the fault and restart the conductor.
- Expect. The failed transaction leaves the result available and the task in review. The restart records the risk once and returns the task to Builder with the findings already stored at job completion.
Where: ci
Status: passed 2026-12-03 in CI (job `stack`, checks A03b, PR #603): on the compose stack a CHECK constraint refused `review.raised`; the conductor logged the constraint, the task stayed in `review` with the Verifier job unconsumed and no risk event; after the constraint was dropped the retry recorded the risk once, consumed the verdict, sent the task back to Builder with the finding and, after the second Verifier pass, held it for a person (`human_review`). Not covered: a conductor restart between the refusal and the retry (the service kept running); the refused `task.moved` variant.
