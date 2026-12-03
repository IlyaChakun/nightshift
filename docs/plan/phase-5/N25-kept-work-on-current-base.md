# N25. Kept work moves onto the current base

State: open

Source: market-brain task #1045, 2026-12-03 (coordinator relay). After market-brain PR #30 listed `docs/how-we-work.md` in `.nightshift/project.yaml`, the Builder jobs of the continued task (job 229 and the next) ended at once with `runner: project instructions docs/how-we-work.md: ... no such file`. The job read `instructions` from `project.yaml` on the current main, while its worktree started from the kept work's older base, which lacked the file.

Built, live check pending.

- Before a pull request exists, kept work ([N24](N24-builder-keeps-returned-work.md)) moves onto the current base when its patch still applies there (`git apply --check`); work that conflicts stays on its own base. On an open pull request nothing changes.
- The runner skips a listed instruction file that the checkout does not have and logs `project instruction file skipped`; the other files still reach the agent. A path that leaves the worktree, or a file over the size cap, still fails the job.
- The instruction list still comes from `project.yaml` on the current main, not from the job's commit: an open pull request's tip may carry Builder's own edits to that file. Where the commit stays older (conflicting kept work, a pull request behind main), the skip above covers it. Onboarding validation (`internal/customization/onboard/validate.go`) still reports a listed file the repository lacks.

Check: T4 `TestKeptWorkMovesOntoTheCurrentBase` (`internal/control/dispatch/keptwork_integration_test.go`, fails without the fix), T1 `TestMissingInstructionFileIsSkipped` (`internal/execution/runner/context_test.go`). Live check: [`N25-kept-work-on-current-base.md`](../../live-checks/N25-kept-work-on-current-base.md).
