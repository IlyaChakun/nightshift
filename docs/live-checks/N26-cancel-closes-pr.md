# Cancel closes the task's pull request

Plan: `docs/plan/mvp-followups/README.md`, item N26; source: market-brain task 1068 (2026-12-04). Runs on the owner's Mac stable instance, on a tag that holds N26, in the sandbox channel.

1. Post a small task and let it reach `checks` with an open pull request.
2. Cancel it with the Cancel button or `nightshift cancel <id>`.
3. Wait for the next sweep (at most 10 minutes) and open the pull request on GitHub.

Expect: the pull request is closed, not merged, with one comment that names the task and says the branch stays; the branch `ns/<id>` still exists; `nightshift status --task <id>` shows the event `pr.closed_on_cancel`. Not proven on fakes: the GitHub App's rights to comment and close on a real repository.

Where: stack
Status: pending
