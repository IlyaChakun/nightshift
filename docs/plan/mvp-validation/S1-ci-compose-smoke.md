# Run the real compose stack in CI before the Mac

State: proposed

Source: `docs/research/mvp-validation-timeline.md`. Seven of the ten defects the Mac found on 2026-11-28 came from the real worker container (its uid, capabilities, networks and proxies); CI starts only the deployer on a real engine (`make engine-test`), and `make drill` and the sandbox task run only inside `deploy/upgrade.sh` on the Mac. Each such defect cost a fix and a full Mac round.

Scope: a CI job that starts `deploy/docker-compose.yml` with the `fake` harness and the `deploy` profile, runs `make drill`, takes one task from intake through a `compose-local` preview to `released`, and probes from the worker as the agent uid: the preview URL through `egress-preview`, a write to the acceptance evidence folder, a read of a mirror owned by another uid. One step kills the worker mid-job and expects the retry to finish. It runs when `deploy/`, `internal/execution/runner/`, the worker image or `scripts/drill.sh` change, and nightly.

Done when: the job fails on a branch that reverts #474, #477 or #483 and passes on `main`; its run time is measured and recorded here.

Built so far (J15 step 3): job `stack` of `verify.yml` runs `make drill` on path changes; first run on #594: `make drill` 22 of 22 passed, job 3 min 9 s (check-run times 12:38:56 to 12:42:05 UTC, 2026-12-03). Not built: the task through a preview to `released`, the three probes as the agent uid beyond the drill's, the worker killed mid-job, the nightly run.

Priority: first of the code items in this folder. It would have caught defects 2, 4, 5, 6, 7 and 10 of the timeline before the Mac (estimate).

## Split into small PRs (2026-12-03)

Read from the code on `main` be62f20: the code host's twin (`internal/adapters/github/fake`) is an in-process `httptest` server with no Git transport; the tenant config cannot set the forge's base URL (`github.Client.BaseURL` is never set from it); the `fake` chat adapter lives in memory, so another process cannot drive it. The service therefore cannot yet run against twins in compose. Order, each one PR under the cap, each with a T6 test:

- **S1a. Twins as processes** (decided: [ADR 0033](../../adr/0033-twins-run-as-a-tagged-subcommand.md)). `nightshift twin github` behind the build tag `twins` serves the code host's twin and Git smart HTTP over bare repositories; `code_host.api_url` and `code_host.git_url` in `instance.yaml` (per instance, since one forge serves every tenant) point the forge, the App and every remote at it. Done when a T6 test clones, pushes a branch and opens a pull request through the twin process with the service's own clients, and the production build has no `twin` command. No check moves.
- **S1b. The service in the CI job.** A compose profile `ci`: service, worker with the `fake` harness, the twin, a tenant with `chat: fake`, driven by the door CLI (`task add`, `approve`). One task reaches `released`. Targets, by their Run text (estimate): `J6`, `K3`, `K9`, `M3`, `N20`, `L7`.
- **S1c. Faults.** Kill the worker mid-job, stop the service longer than a lease, refuse a book write. Targets: `A02a`, `A03a`, `A03b`, `A04`, `A06a`, `G5`.
- **S1d. Previews.** `compose-local` from the CI stack with `egress-preview`. Targets: `P6a`, `P6d`, `V2`.
- Not in CI by design: `V1-*` and `J13`, `J14` (they run `deploy/upgrade.sh` on the Mac's development stack); `C14` and `J12` need real toolchain installs through the egress allowlist.

S1a-1 built (the twin as a process): `fake.NewServer`, `GitRoot` with Git smart HTTP, real merge and push commits, and `nightshift twin github` in a `-tags twins` build; `make test` runs its T6 test (`TestTwinGitHubServesTheServicesClients`). Git is served with `git upload-pack|receive-pack --stateless-rpc`, so the twin image needs only `git`, not `git-http-backend` (Alpine's package split was not checked). S1a-2 built: `code_host.api_url`/`git_url` in `instance.yaml` reach the forge client, the App, the conductor's remotes and `tenant init --config`; token path only. S1b built (merged in #599 after the `stack` job ran it green, 2026-12-03 14:28 UTC): `make smoke` (`scripts/stack-smoke.sh`) starts the compose stack with `deploy/docker-compose.ci.yml` (profile `ci`: the twin built from the Dockerfile target `twins`, tenant `example-ci` with chat and tracker in memory, the worker on the fake harness), adds a task with the door CLI and waits for `released`, then reads the merge in the twin's repository. A task from the door CLI goes straight to Builder, so there is no spec card to approve. The twin reports one passing check (`--ci-check`). The fake harness left its patch root-owned in the agent's workspace; found on a native run as the agent uid and fixed here. No check moves yet: the smoke takes one task to `released` and reads the merge; it does not run the steps of `J6` (timestamps within 3 s), `K3` (search of an old task's words), `M3` (two tenants) or `N20` (a window of market-brain tasks), and `K9` and `L7` are `Where: model`. Each needs its own assertion in the smoke before it moves.

Each PR moves its targets to `Where: ci` only after the job ran them green; the count in [`live-checks.md`](../live-checks.md) follows.
