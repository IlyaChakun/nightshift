# Cancel closes the task's pull request

Plan: `docs/plan/mvp-followups/README.md`, item N26; source: market-brain task 1068 (2026-12-04). Runs on the owner's Mac stable instance, on a tag that holds N26, in the sandbox channel.

1. Post a small task and let it reach `checks` with an open pull request.
2. Cancel it with the Cancel button or `nightshift cancel <id>`.
3. Wait for the next sweep (at most 10 minutes) and open the pull request on GitHub.

Expect: the pull request is closed, not merged, with one comment that names the task and says the branch stays; the branch `ns/<id>` still exists; `nightshift status --task <id>` shows the event `pr.closed_on_cancel`. Not proven on fakes: the GitHub App's rights to comment and close on a real repository.

Where: stack
Status: passed 2026-12-04 on `factory-stable-2026-12-04.2` (160b376): sandbox task #1073 was canceled at `checks` with `nightshift cancel` at 12:08:30 UTC; the sweep closed pull request #128 at 12:13:41 with one comment that names the task and says the branch stays; branch `ns/1073` is kept; the task has the event `pr.closed_on_cancel` (by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read). The same upgrade's sweep closed the older canceled sandbox pull requests #72, #73 and #75 the same way. Not run: the Cancel button in chat.
