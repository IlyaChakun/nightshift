# A Builder round the checks send back keeps its work

Plan: `docs/plan/mvp-followups/N24-builder-keeps-returned-work.md`; source: market-brain task #1038, 2026-12-02, where retry job 164 began from an empty worktree after job 163 was sent back. Runs on the stable instance at the first real task whose Builder round a check sends back.

1. Find the task with `nightshift status --task <id>`: a `builder.returned` or a `needs_research` stop, then a `builder.kept` event.
2. Read the next Builder job's start in its timeline (`task_timeline` on the door) and its first files.

Expect: the next round's base is the returned round's base, its worktree holds the returned files at the start, and its pull request carries both rounds' changes; a push records `builder.kept_cleared`. Not proven on fakes: the worker's real checkout and a real harness continuing from the files.

Where: model
Status: pending
