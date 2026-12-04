# N24. A sent-back Builder round keeps its work

State: open

Source: market-brain task #1038, 2026-12-02 (`/mnt/project-files/reports/market-brain-e2e-2026-12-02.md`, line 74): Builder job 163 ran 17m45s and wrote the API, the web app and ADRs; the dependency check sent it back, and retry job 164 began from an empty worktree.

Built, live check pending. When the checks send a Builder round back, or it stops blocked or on a broken environment before a push, the conductor records `builder.kept` for that job. The next Builder job carries the job's patch as `start_patch` with the same base; the worker applies it before the role starts, so the round's own patch carries both rounds. On an open pull request the kept work is used only when it was built on the current branch tip. A push records `builder.kept_cleared`.

Check: T4 `TestASentBackRoundsWorkStartsTheNextRound` (`internal/control/dispatch/keptwork_integration_test.go`), T1 `TestAppliedKeptWorkIsPartOfTheNextDiff` (`internal/execution/gitops`). Live check: the next real Builder round that a check sends back; its retry's worktree holds the earlier files.
