# Stream — upgrade the stable instance without pausing tenant work

Owned by the session working on this stream; another session proposes an item as a new file here. Rules and limits: `docs/plan.md`. Source: the owner, 2026-12-03, after an upgrade's checks held a market-brain Lead job for about 37 minutes (the Mac thread's measure): upgrade blue-green, and ship a frontend-only change alone. The owner chose a shared subscription queue over checks on a paid API key (2026-12-03). Decision: ADR 0036; design section 10, point 9.

Done when: on the owner's Mac, one `deploy/upgrade.sh` runs its checks while a tenant job runs on the stable worker, switches without cutting a job off, and one `deploy/upgrade.sh --ui-only` restarts only the `ui` service (live checks B1, B2, B3 under `docs/live-checks/`).

## Status

- Last done: live checks of 2026-12-04 on factory-stable-2026-12-04 (5164b44): B1 passed; B2 step 2 and B3 without a lock wait passed. `deploy/upgrade.sh` refuses a checkout older than the commit it installs (that run built the release without its version).
- Next: B2 step 1 at the next UI-only commit; B3 with a real lock wait (a tenant job and a check job at once).
- Open: none for the owner.

## Rules for this stream

- One subscription session at a time holds across both stacks (design section 12); no item may let two run at once.
- The stable instance's protections stay: checks before a tag, rollback to the previous tag, the doctors.
- Each item adds its live check; the Mac thread runs it at the next upgrade.

## Items

- [x] B1. `feat(worker): drain before a switch` — `SIGUSR1` makes the worker finish its job, claim no other and log `worker drained` (`runner.DrainedMsg`); `scripts/stable.sh up` drains the old release's worker after the build, waits up to `NIGHTSHIFT_DRAIN_SECONDS`, stops it, then starts the new one; a release without the drain gets no signal. T1 in `internal/execution/runner/runner_test.go`, T6 in `deploy/stable_test.go`; live check passed 2026-12-04 ([`B1-drained-switch.md`](../../live-checks/B1-drained-switch.md)).
- [x] B2. `feat(deploy): UI-only update` — `scripts/stable.sh ui <tag>` builds and restarts only `ui`; `deploy/upgrade.sh --ui-only [commit]` checks CI, that the difference to the running tag lies only under `ui/` and `deploy/ui/`, runs `scripts/ui-image-check.sh`, tags, runs it and checks that the UI answers, else starts the one before; `scripts/stable.sh up` restarts a running `ui` from the new tag too. T6 in `deploy/upgrade_ui_test.go` and `deploy/stable_test.go`; merged, live check pending ([`B2-ui-only-update.md`](../../live-checks/B2-ui-only-update.md)).
- [x] B3. `feat(worker): one subscription session across stacks` — `deploy/docker-compose.sublease.yml` mounts the external volume `nightshift-sublease`, which `scripts/stable.sh` and `deploy/upgrade.sh` create and add; the runner holds an exclusive `flock` per subscription harness and auth while its CLI runs, in a root-only directory, and brackets a wait with `lease.waiting` and `lease.waited`; the journey checks, the journeys' timeout and the sandbox task's leave waits out, an open one included; `deploy/upgrade.sh` pauses the stable worker unless that worker mounts the volume and the commit has the file. T1 in `internal/execution/runner/sublease_test.go`, `internal/observability/journey/journey_test.go`, `internal/testing/journeyrun/journeyrun_test.go`; T6 in `deploy/upgrade_test.go`, `deploy/stable_test.go`; merged, live check pending ([`B3-shared-subscription-session.md`](../../live-checks/B3-shared-subscription-session.md)).
