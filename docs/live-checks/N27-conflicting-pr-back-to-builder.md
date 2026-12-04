# A pull request that conflicts with main goes back to Builder

Plan: `docs/plan/mvp-followups/README.md`, item N27; source: market-brain task 1068 (2026-12-04). Runs on the owner's Mac stable instance, on a tag that holds N27, in the sandbox channel.

1. Post a small task that adds a line to a file, for example `docs/notes.md`, and let it reach `checks` with an open pull request.
2. Before its CI reports, or with CI paused, merge a commit to the sandbox repository's main that changes the same line.
3. Watch the task with `nightshift status --task <id>` and the worker log.

Expect: within a few ticks the task goes `checks -> building (findings)` with a `pr.conflict` finding that names the file; the next Builder job's base is the new main commit and the worker log has `kept work applied with conflicts`; Builder's push puts the branch on main, the pull request is mergeable again, CI runs, and the task goes on. Not proven on fakes: GitHub's real `mergeable_state` on a conflicting pull request and a real Builder resolving markers.

Where: model
Status: pending
