# N26. Cancel closes the task's pull request

State: open

Source: market-brain task #1068, 2026-12-04 (defect log of the market-brain thread). The owner canceled the task at 00:33 UTC, and its pull request #53 stayed open until a person closed it by hand. Design section 7, "Cancel", says the pull request closes.

Built, live check pending.

- The conductor's preview sweep (every 10 minutes, every minute while a task waits for a preview slot) also lists the tenant's tasks canceled in Nightshift (the `cancel` event) in the last 7 days that have a pull request. An open one closes, then gets a comment that names the task and says the branch stays. Nothing is deleted.
- A task canceled because someone closed its pull request on the code host is not swept: a person who reopens it keeps it open. A refused close leaves no comment, so a retried sweep never repeats one.
- A pull request already closed or merged is left as it is. Each task is dealt with once (event `pr.closed_on_cancel`); a code host error retries on the next sweep.
- The 7-day window keeps a new instance from closing pull requests of tasks canceled long ago that a person may have taken over.

Check: T4 `TestCancelClosesTheTasksPullRequest`, `TestARefusedCloseLeavesNoComments`, `TestAPullRequestClosedAndReopenedByAPersonStaysOpen`, `TestCancelLeavesAClosedPullRequestAlone` (`internal/control/dispatch/cancelpr_integration_test.go`), T2 `TestClosePRCommentsAndCloses` (`internal/adapters/github/github_test.go`). Live check: [`N26-cancel-closes-pr.md`](../../live-checks/N26-cancel-closes-pr.md).
