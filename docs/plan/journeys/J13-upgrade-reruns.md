# J13. An upgrade rerun on the same commit, and leftover tasks of the check book

State: open

Source: the coordinator, 2026-12-02, after the night's Mac upgrades. A rerun on the same commit asked for the same journey changes, and Lead canceled them as duplicates ("Task 93 made the same request"). Smoke tasks of 2026-11-25, left open in the development book and looping on a GitHub App 404, failed the log step, because only sandbox and journey tasks were canceled, by title.

What is built (merged, live check pending):

- `deploy/upgrade.sh` tags the journeys with the short commit and the run time in UTC (`<commit>-<MMDDhhmm>`), so each run asks for a new change.
- Right after the development stack is healthy, it cancels every task earlier runs left open in that book, of any tenant and title; only released and rolled-back tasks stay, since cancel cannot end them. A task the factory will not cancel is named, and the log step leaves out the lines that carry its id.

Tests: `deploy/upgrade_test.go` (`TestLeftoverTasksAreCanceledAndTheirLogsLeftOut`, `TestTheJourneysRunBeforeTheTagAndStopItOnAFinding`).

Done when: the live check [`J13-upgrade-reruns.md`](../../live-checks/J13-upgrade-reruns.md) passed on the owner's Mac.
