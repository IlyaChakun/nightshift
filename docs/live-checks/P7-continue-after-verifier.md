# P7 — the Verifier hears the owner's later words, and Continue re-runs it

Plan: item P7 in [`docs/plan/phase-6/README.md`](../plan/phase-6/README.md); source: the live checks of 2026-11-29 on `factory-stable-2026-11-29.5`, sandbox task #1031 (acceptance escalated against the task title after the owner had changed the request in the thread) and #1033 (Continue after an acceptance escalation ran Builder, which changed nothing, and the task escalated again). Checked on twins only: `TestAcceptanceSeesTheOwnersLaterWords`, `TestContinueAfterAnAcceptanceEscalationRunsAcceptanceAgain`, `TestContinueAfterAReviewEscalationReviewsAgain`, `TestContinueResumesTheStepThatStopped` and the journey replay `rebuild-after-verifier`.

Runs on the owner's Mac stable instance, on a tag that holds P7, on `example-solo`.

1. Add a docs task that asks for two items. Before the spec, write in the thread "exactly three items, not two". Approve the three-item spec.
2. The acceptance job's `prompt` in its payload in `book.jobs` carries both owner messages and the line "judge against the latest". The verdict does not say the spec contradicts the owner.
3. On a task whose acceptance escalates, press Continue: `task_timeline` shows `escalated → preview → acceptance` and a new Verifier job on the same head, and no new Builder job.

Not proven on fakes: that a real Verifier reads the later message as the request, and that the preview comes up again after its teardown.

Where: model
Status: pending
