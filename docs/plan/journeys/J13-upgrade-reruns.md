# J13. An upgrade rerun on the same commit, and leftover tasks of the check book

State: done

Source: the coordinator, 2026-12-02, after the night's Mac upgrades. A rerun on the same commit asked for the same journey changes, and Lead canceled them as duplicates ("Task 93 made the same request"). Smoke tasks of 2026-11-25, left open in the development book and looping on a GitHub App 404, failed the log step, because only sandbox and journey tasks were canceled, by title.

What is built (merged, live check pending):

- `deploy/upgrade.sh` tags the journeys with the short commit and the run time in UTC (`<commit>-<MMDDhhmmss>`), so each run asks for a new change.
- Right after the development stack is healthy, it cancels the sandbox and journey tasks earlier checks left open (not one in `ready` or `merging`, which the merge train may be merging), and names every other task open in that book. Those are not canceled, since the book may be a person's own development instance; the log step leaves out their lines that carry `"task":<id>`. A line of theirs without a task id still fails it.

Tests: `deploy/upgrade_test.go` (`TestEarlierTasksAreCanceledOrLeftOutOfTheLogs`, `TestTheJourneysRunBeforeTheTagAndStopItOnAFinding`).

Done when: the live check [`J13-upgrade-reruns.md`](../../live-checks/J13-upgrade-reruns.md) passed on the owner's Mac.
