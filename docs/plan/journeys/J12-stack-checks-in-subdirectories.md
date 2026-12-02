# J12. Stack checks in subdirectories, and no self-merge of unchecked code

State: open

Source: the coordinator, 2026-12-02, after a pull request of the first real tenant that did not compile was merged by the factory. The repository keeps `go.mod` in `api/` and `tsconfig.json` in `web/`, nothing at the root; stack detection looked at the root only, so no stack tool ran (`check.stack_absent`), the project's `verify` built only docs, and every gate was green.

What is built:

- The runner finds a listed stack at the root and in each top-level directory (not hidden, not `node_modules`, `vendor` or `testdata`) and runs the stack's tools there, named `<tool>-<dir>`; report paths and fingerprints include the directory (`check.Tool.Dir`). A directory the patch turned into a symlink fails the tool; one it deleted skips it.
- The `go` pack gains `go-build`, which compiles every package and its tests and runs none (needs only `go`; vet warnings do not block). The `ts` pack's `tsc` runs `npm ci --ignore-scripts` first when `node_modules` is missing; a failed install blocks as the environment's (`check.DependenciesMissing`), not as Builder's.
- A stack the patch changed (a file other than Markdown in its directory) whose tools the worker lacks emits `check.stack_unchecked`.
- The review gate holds a change for a person when any check of the task emitted `check.nothing_to_run` or `check.stack_unchecked`, whatever the review mode, and records `review.unchecked` once per head. A job that cannot record these events, or `check.started`, fails.

Limits: a stack two levels down (`services/api/go.mod`) is not found; a project names it in its `verify` until project packs or `project.yaml` can name stack roots.

Tests: `internal/execution/runner/present_test.go` (the `api/` and `web/` layout), `internal/assurance/check/run_test.go` (a tool in its directory), `internal/control/dispatch/unchecked_internal_test.go` and `unchecked_integration_test.go` (the hold).

Done when: the live check [`J12-stack-checks-in-subdirectories.md`](../../live-checks/J12-stack-checks-in-subdirectories.md) passed on the first real tenant.
