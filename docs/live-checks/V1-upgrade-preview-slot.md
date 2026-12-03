# The upgrade check does not wait for a preview slot an earlier check holds

Plan item V1 of `docs/plan/mvp-validation/`; source: `deploy/upgrade.sh` (`cancel_old_checks`), `internal/control/dispatch/tick.go` (`teardownEveryWaiting`).

Failed run, 2026-11-29 09:15 UTC, by the Mac thread's account (not read here): the sandbox task of `deploy/upgrade.sh` waited 600 s in `preview` for the only slot (`capacity.previews: 1`), held by the task of an earlier check; the teardown sweep runs every ten minutes. Fix: the check cancels earlier sandbox tasks that have not ended before it adds its own, and while a task of a tenant with a preview limit is in `preview` the sweep runs every minute.

Run on the Mac right after a check that left its sandbox task waiting (for example in quiet hours before the fix of `V1-upgrade-in-quiet-hours.md`, or stopped by hand): `deploy/upgrade.sh --check-only`.

Expected:

- the earlier sandbox task is `canceled` (`nightshift status --task <id>` on the development stack);
- its preview is gone within about a minute (`docker compose ls` shows no `nscheck` project of that task) and the log says `preview torn down`;
- the new sandbox task reaches `released` within the check's 600 s.

`TestEarlierCheckTasksAreCanceledBeforeTheNewOne` and `TestTheSweepComesSoonerWhileATaskMayWaitForASlot` cover the logic on stand-ins.

Partial run, 2026-11-29, by the Mac thread's account (`~/nightshift-evals/2026-11-29/slot-*.txt` on the Mac, not read here): the `cancel_old_checks` path was not exercised.

Where: stack
Status: pending
