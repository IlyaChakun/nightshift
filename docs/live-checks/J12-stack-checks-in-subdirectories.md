# Stack tools run in api/ and web/, and unchecked code waits for a person

Plan: `docs/plan/journeys/J12-stack-checks-in-subdirectories.md`; runs on the owner's Mac after an upgrade to a commit that holds J12.

1. Let a task of the first real tenant (Go in `api/`, TypeScript in `web/`) that changes Go code in `api/` reach checks.
2. Read the job's events and its `check/` artifacts directory.

Expect: logs `go-build-api.log` and `tsc-web.log` exist; no `check.stack_absent` for `go` or `ts`; a patch that does not compile ends with `go-build-api.failed` and goes back to Builder. If the worker lacks `go`, the job shows `check.stack_unchecked` and the task waits in `human_review` with `review.unchecked` in its history. Not proven on fakes: `npm ci` through the egress proxy in `web/`, and the time `go-build` and `tsc` add to a check.

Where: stack
Status: pending
