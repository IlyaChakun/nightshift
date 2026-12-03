# Revert the change after a rollback

The [phase 6 P6c item](../plan/phase-6/README.md) takes a rolled-back change out of the base branch through a revert pull request and freezes the repository's train until it merges.

On a test tenant with a `compose-local` release and an earlier healthy revision, ship a task whose production smoke fails (for example a healthcheck that never passes). Expect the task in `rolled_back` and production back on the earlier revision. Within a few ticks a pull request `Revert <task title>` from `ns/<task>-revert` opens on the code host, and the task's thread gets one card in the chat language with a plain reason (the new version did not become healthy, or the smoke check failed; the deployer's output stays in the log), the revision live again and the revert pull request link. A second task that reaches `merging` meanwhile stays there. After the revert's checks pass the factory merges it, the task moves to `building` with a `release.rolled_back` finding, and the second task's train goes on. Then repeat with a commit on the base branch that edits the same lines before the revert: expect one blocker card in the task's thread, no revert pull request and the train still held, and after a revert by hand the task in `building`. Record the task IDs, the pull request links and `nightshift status --task <id>`.

Failed run, 2026-11-28 (task #1012, `V5-C-1012.txt` on the Mac, by the Mac thread's account, not read by the thread that recorded it): the rollback to the earlier revision and revert PR #49 worked, but the owner got no chat message about either. Fix: `tellRolledBack` in `internal/control/dispatch/revert.go`, test `TestARollbackTellsTheOwnerOnce`.

Run, 2026-11-28 on 1f9443b (task #1016, by the Mac thread's account): the card came, but with raw container output cut mid-word; fixed with a plain reason (`TestARollbackCardNamesAFailedRolloutPlainly`).

Run, 2026-11-29 on 1e1e442 (`factory-stable-2026-11-28.9`, task #1018, by the Mac thread's account, `~/nightshift-evals/2026-11-29/rollback-1018.txt` on the Mac, not read here): release dd38a2b failed and production rolled back to c7c26ba. The App merged revert PR #59, and the card gave a plain reason. The next release without the bad change is task #1013 (`V5-D-1013.txt`). Not run: a second task held in `merging`, and a conflicting revert.

Where: outside
Status: passed 2026-11-29 on task #1018; the held second task and the conflicting revert are not run yet
