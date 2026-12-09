# Builder and Verifier can read the standards their checklist names

Plan item G8 of `docs/plan/go-quality/`; source: finding F3 of `docs/research/go-quality-audit.md`. The owner chose on 2026-11-27 to give the agent `/standards` read-only.

Run on a real stack with the `claude` harness: queue a Builder job on a synthetic Go task (`example-solo`). Expected: the job's checklist line reads `Go style (go.style), details: /standards/industry/go/style.md`, the agent's transcript shows it read that file without a permission error, and a write to `/standards` fails (the files belong to root). Repeat with `codex` when its live check runs.

The unit tests `TestAgentCanReadTheStandards` (runner, fake harness) and `TestChecklistPathsAreInTheWorker` (repository files and the Dockerfile) cover the logic only.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: in part. As uid 20001 in the worker, `/standards/industry/go/style.md` is readable and `touch /standards/x` fails with "Read-only file system". Not seen: the checklist line and the agent's transcript, which need a Go task (the sandbox is not a Go stack).

Run 2026-12-09 on `factory-stable-2026-12-09.2` (fe859be), by the Mac thread's result file (`live-round-2026-12-09.md` in the project files), read by the thread that records it; raw output in `~/nightshift-evals/2026-12-09/` on the Mac, not read (`D3-G8-job-payload.json`): in part. The checklist line is there, worded "Go code follows the rules in style.md that no linter checks (go.style), details: /standards/industry/go/style.md"; the transcript has no read of the file, so the agent did not open it.

Where: model
Status: pending
