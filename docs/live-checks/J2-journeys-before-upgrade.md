# The journeys run before each upgrade and catch a stuck task

Plan: `docs/plan/journeys/README.md`, item J2; source: the owner, 2026-11-29. Runs on the owner's Mac, on a `main` commit that holds J2.

1. `deploy/upgrade.sh --check-only` with the development stack serving `example-solo`.
2. Watch the step `upgrade: journeys`: three tasks `journey large-doc|owner-question|spec-edit <short>` are added one after another.

Expect: each line reads `journey <name>: task #N in released: ok`, or the run fails before any tag with the task and the rule named. The second run of `large-doc` inserts a line before the ledger's final blank line and reaches a pull request (the patch of 2026-11-29 that never applied). Note the duration of the step and, from `task_timeline`, the tokens of the three tasks.

Item J11: each spec of the run says `merge: factory` (or goes back once with that choice), so `large-doc` ends in `released`, not `human_review`.

Item J9: `spec-edit` reaches `released` without an acceptance escalation; a journey that stops names the reason from the task's newest card.

The thread note of #529 ("Builder opened pull request #N") is what satisfies `pr_in_thread`.

Run 2026-12-03, by the Mac thread's account on `factory-stable-2026-12-03` (02b6283), not read from here (no evidence path reported): the upgrade check ran the three journeys and reported 3 of 3 passed, so `large-doc` reached `released` (J11) and `spec-edit` passed acceptance (J9). Not noted: the step's duration and the tokens of the three tasks.

Where: model
Status: passed 2026-12-03 on 02b6283, journeys 3 of 3 passed (the Mac thread's account, tag `factory-stable-2026-12-03`, not read from here)
