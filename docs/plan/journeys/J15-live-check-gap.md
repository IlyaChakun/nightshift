# J15. Live checks run by themselves, not only on the owner's Mac

State: open

Source: the owner, 2026-12-03 ("almost every report says it was not checked live; tests and evidence look thin"). Measured on main 17799a4 the same day.

## The gap

- `docs/live-checks/`: 76 checks, 60 pending, 16 passed. The 24 earlier entries in [`live-checks.md`](../live-checks.md): 15 pending, 1 failed, 7 passed, 1 in part.
- Every pending check runs on the owner's Mac, at a stable upgrade. Only 4 passes were recorded after 2026-11-29.
- The planning thread estimated that about half need only the compose stack and the `fake` harness; the count below says about a third.
- market-brain already starts the real stack in CI: its `e2e` job runs `docker compose up --build --wait` and Playwright (3 min 51 s on #31, 3 min 33 s on #32, from the check-run times). Its Playwright file holds the three tests of step 0.1.1; #31 and #32 changed no `web/e2e/` file, so no test opened their new screens.

## Causes

1. market-brain's rule, `docs/engineering.md` section 2.2: one Playwright smoke in the MVP; per-step scenarios start at 0.1.6.
2. Builder's worker has no Docker, so its report says "Not run: `docker compose up`, Playwright" even when the PR's CI ran both minutes later.
3. Nightshift's CI has no compose stack: only the deployer on a real engine. [`S1`](../mvp-validation/S1-ci-compose-smoke.md) would add it and is still proposed.
4. Model checks wait for an upgrade; [`J8`](J8-nightly-journeys.md) is not built.

## Steps, in order

1. **market-brain: one Playwright test per step.** Change section 2.2 so each step adds a test of its "check in 5 minutes" scenario to `web/e2e/`, in the CI job that already starts the stack; `make verify` fails when a screen in `web/app/` has no test that opens it. Owner's decision: it changes a rule he approved. Done through a factory task on market-brain, not from this repository.
2. **Credit CI in the report** (built, live check pending: [`J15-ci-credit.md`](../../live-checks/J15-ci-credit.md)). When a task's PR has green check runs, the task's chat result names them ("CI started the stack; e2e passed") and Builder's "Not run" lines that CI covered are dropped. Code in `internal/`, tenant-neutral: it reads check-run names, never a tenant path.
3. **Build S1** (the drill part is built: job `stack`; the rest stays in S1) as written, then give each file in `docs/live-checks/` a line `Where: ci`, `model` or `outside`; the S1 job runs the `ci` ones on every change to `deploy/`, the runner or the worker image, and records their result.
4. **Model checks nightly, within a cap.** J8 runs the `model` checks along with the journeys, only on nights when such a check is pending, and stops at the subscription limit.

## Where each check runs (recorded 2026-12-03)

`scripts/repo-check.sh` requires one `Where:` line per check file: `ci`, `stack` (needs the compose stack and the service), `model` or `outside` (Slack, claude.ai, a tracker, a test repository, a second machine). By each file's Run text, one read each (estimate): pending 61 = `stack` 19, `model` 20, `outside` 22, `ci` 0; passed 16 = `ci` 1, `stack` 3, `model` 5, `outside` 7. About a third, not half, can move to a compose stack.

The `stack` job of `verify.yml` runs `make drill` when `deploy/`, the Dockerfile, the runner, the harnesses, the deployer or the drill change. It starts the worker image, the source of seven of ten first-run defects (S1), but runs no task, so no pending check is `ci` yet. The `stack` ones follow when it starts the service with the `fake` harness and twins of the code host and chat.

## Not doing

- A gate that blocks a merge until a live result exists: the queue grows faster than the Mac runs it, so it would stop work instead of checking it. Moving checks into CI fixes the cause.
- More unit tests on fakes: they prove logic only.

## Cost and counter-argument

- CI minutes: standard runners are free for public repositories ([GitHub Docs, Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions), read 2026-12-03). Step 4 uses subscription time on nights with pending model checks.
- Against: the defects the owner found live were mostly model behaviour (Lead mistakes, N17), which a `fake` stack never sees. Steps 1 to 3 move the checks that need no model off the Mac, so its runs go to the model and outside checks.

## Done when

- market-brain: the next step after the rule change merges with a Playwright test of its screen, green in CI.
- Nightshift: the S1 job runs on `main`; the share of pending checks marked `ci` falls to none older than one day; this file records the new counts.
