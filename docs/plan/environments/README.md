# Stream — tenant environments, promotion and deploy credentials

Owned by the session working on this stream; another session proposes an item as a new file here. Rules and limits: `docs/plan.md`. Source: the owner, 2026-12-04: the factory owns merge and deploy per tenant, each tenant with its own environments, deploys without a model, an agent only for the deploy strategy and for a failed deploy, a person's button for production, a screen that shows what runs where. Decision: ADR 0037; design section 17, "Environments and promotion" and "Deploy credentials".

Done when: on the owner's Mac a real tenant with one `local` environment gets a merged change deployed with no model call, a deliberately broken deploy opens a task that carries the masked log, and the UI shows the live revision of that environment (stage 1). Stage 2 is done when a second, remote environment of a tenant is promoted by a person's button and a deploy job of one environment is shown unable to read another's secret or reach another's host.

## Status

- State: open for stage 1 (owner, 2026-12-04, `docs/decisions.md`, "Taken"); stage 2 is proposed.
- Last done: E4, a failed deploy becomes a task with its log; E1–E3b before it. Live checks pending.
- Built before this stream and reused: the `Deployer` interface, `compose-local`, the deployer service, the deploy step journal, the automatic rollback and revert, the production button (phase 6).
- Next: E5.
- Not verified: whether the first real tenant declares a release target today; its repository was not read.

## Rules for this stream

- Stage 1 adds no secret, no egress host and no account. Stage 2 starts only with a tenant that needs a remote environment, and each secret and host goes to the owner first.
- No tenant, platform or vendor name in the core; a platform is an adapter under `internal/adapters/deploy/`.
- A deploy step calls no model. A test fails if a deploy step can reach a harness.
- One item, one PR, under ~400 changed lines, each with its live check under `docs/live-checks/`.

## Items

Stage 1, local only:

- [x] E1. `feat(schema): environments in the tenant and the project` — `environments` in `schemas/tenant.json` (name, order, `promote`, `production`, secret names, hosts) and a target per environment in `schemas/project.json`; today's `capabilities.release` reads as one environment (`config.Stages`: the tenant's first, else `release`, `auto`); `config validate` refuses an environment the tenant does not list, `production` with `promote: auto`, and a secret name or host outside the tenant's list; T1 in `internal/customization/config/environments_test.go` and `cmd/nightshift/configcmd_test.go`; merged, live check pending ([`E1-environments-config.md`](../../live-checks/E1-environments-config.md)).
- [x] E2. `feat(deploy): operations name their environment` — the environment in `deployapi.EnvRef` (`Env`) and in `Release` and `Rollback`; `compose-local` projects and the deployer's checkouts named per environment (`ns-<tenant>-env-<name>`, `composelocal.EnvName`); the contract suite checks that named environments keep their own live revision and way back and that a preview is never released; T1 in `internal/execution/deployapi/deploytest`, `internal/control/deploy/deploy_test.go`, `internal/adapters/deploy/composelocal`; merged, live check pending ([`E2-environment-projects.md`](../../live-checks/E2-environment-projects.md)).
- [x] E2b. `feat(book): deployments per environment` — migration `00027_deployments.sql`: a `deployments` table (tenant, environment, task, revision, previous, decision `auto` or `button:<person>`, result, detail, times; read by `readapi_ro`) beside the step journal, and `deploy_env_steps` for the release steps of a named environment, so one task's release can go to several environments while `deploy_steps` keeps its key (expand-only); `deploy.Runner.Release` records each result once (`Journal.Record`); T1 in `internal/control/deploy/deploy_test.go`, T3 in `journal_integration_test.go`; merged, live check pending ([`E2b-deployments-recorded.md`](../../live-checks/E2b-deployments-recorded.md)).
- [x] E3. `feat(dispatch): promotion along the environments` — `deploy.Promote` after the merge: the first stage, then each `auto` environment whose last deployment held (`Journal.Last`), with smoke after each; it stops at a `button` environment, at a first deploy or one after a rollback, and at an environment without a target; a later failure rolls that environment back and the ones before keep the revision; the deploy wiring builds one stage per environment with its own recipe (`config.Stages`, the legacy release keeps the single target); `config validate` accepts targets under `environments`; T1 in `internal/control/deploy/promote_test.go`, `cmd/nightshift/deploywire_test.go`, T4 scenario `testdata/scenarios/deploy-promote.yaml`; merged, live check pending ([`E3-promotion.md`](../../live-checks/E3-promotion.md)).
- [x] E3b. `feat(dispatch): the promotion card` — at a stop, one card bound to revision and environment (migration `00028_promotions.sql`; the card's version is the promotion's id): the revision, its tasks (a newer revision supersedes a waiting or held card and carries its tasks), the environments it passed; Promote or Hold by a person in chat; the conductor's next pass releases a promoted revision with `button:<person>` in `deployments` (`deploy.PromoteFrom`) and goes on along the `auto` environments after it; T1 `internal/control/deploy/promote_test.go`, T3 `internal/control/dispatch/promotion_integration_test.go`, T4 `testdata/scenarios/deploy-promotion-card.yaml`; merged, live check pending ([`E3b-promotion-card.md`](../../live-checks/E3b-promotion-card.md)).
- [x] E4. `feat(dispatch): a failed deploy becomes a task with its log` — a revision that fails its smoke on an environment after the first opens one queued task (migration `00029_deploy_failures.sql`, once per environment and revision) whose text carries a masked, color-free excerpt of the deploy output (the last 40 lines, at most 4000 bytes); a promoted release the platform refuses is tried again with more time between attempts, and after three Lead gets a task with the log of the stage that refused and the card comes back for a new Promote; the first environment keeps the task's own rollback and revert (section 7); T1 `deployfailure_internal_test.go` (masked before cut, no escape codes), T3 `internal/control/dispatch/promotion_integration_test.go`, T4 `testdata/scenarios/deploy-failure-task.yaml`; merged, live check pending ([`E4-deploy-failure-task.md`](../../live-checks/E4-deploy-failure-task.md)). Not covered: a platform failure on the train's first stage still retries in the train.
- [ ] E5. `feat(readapi,ui): what runs where` — one read route and one screen per tenant: environment, live revision, since when, promoted by, revision before, last smoke; no button; contract and Playwright tests as the UI stream requires.
- [ ] E6. `docs(skills): the deploy strategy task` — a Lead skill for "add an environment": the spec names target, recipe, health check, rollback, secret names and hosts; deploy recipe paths are `critical` in the default blast radius; `tenant doctor` checks each environment's target and recipe; T1, T3.
- [ ] E7. Live check on the Mac: stage 1's Done criterion on a real tenant (the Mac thread runs it).

Stage 2, the first remote environment (each needs the owner: a secret and a host):

- [ ] E8. `feat(deploy): a deploy job per environment` — a one-off container with one environment's secret files and a deploy egress list of that environment's hosts; `SecretSource` with the `file` source; `events` rows with secret names, never values; T6 escape tests: another environment's secret, another host, a value in the output.
- [ ] E9. The first remote adapter, chosen by the tenant's target: `compose-ssh`, or the delegated one that starts the tenant's CI deploy and reads its result (question 27).
- [ ] E10. `feat(doctor): secret hygiene` — names and age per environment, a warning after three months, the same value in two environments refused; `docs/secrets.md` and the runbook say how a person adds, rotates and revokes one.

Later, with a tenant that needs it: an external secret store or short-lived credentials as a `SecretSource`; a rollback a person starts (design section 23).
