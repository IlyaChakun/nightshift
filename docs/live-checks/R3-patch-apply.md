# A Builder patch applies as written, or the task escalates

Plan: `docs/plan/phase-5/R3-patch-apply.md`; source: a task stuck in `building` on 2026-11-29. Runs on the owner's Mac stable instance, on a tag that holds R3.

1. Upgrade the stable instance. The stuck task's old patch still fails; on the next tick the task escalates and a Decision needed card names "does not apply". No new "conductor: advance failed ... corrupt patch" line follows for it.
2. Cancel that task and queue it again, or press Continue: Builder writes a new patch.
3. The new patch applies, the branch is pushed and a draft pull request opens.

Expect: `task_timeline` shows `patch.rejected`, the move to `escalated` and, after the new run, the pull request. Not proven on fakes: a real Builder patch of a large document whose last hunk ends in a blank line.

Status: pending
