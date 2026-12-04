# Kept work moves onto the current base; a missing instruction file is skipped

Plan: `docs/plan/mvp-followups/README.md`, item N25; source: market-brain task 1045 (2026-12-03). Runs on the owner's Mac stable instance, on a tag that holds N25, in the sandbox channel.

1. Post a small task whose Builder round the checks send back (as in [`N24-records-before-builder.md`](N24-records-before-builder.md), a new package without a record), so the conductor records `builder.kept`.
2. Before the next Builder job starts, merge a commit to the sandbox repository's main that adds a file and lists it under `instructions` in `.nightshift/project.yaml`.
3. Read the next Builder job with `nightshift status --task <id>` and the worker log.
4. In a second run, list a file under `instructions` that main does not have, and queue one task.

Expect: in step 3 the job's base is the new main commit, its worktree holds both the kept files and the new instruction file, and the job does not end in 0 s. In step 4 the job runs; the worker log has one `project instruction file skipped` line naming the file. Not proven on fakes: a real kept patch on a real tenant repository after main moved on.

Where: model
Status: pending
