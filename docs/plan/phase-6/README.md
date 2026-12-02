# Phase 6 — Verifier, preview, production

Owned by the session working on this phase; another session asks it and does not edit this file. Rules and limits: `docs/plan.md`.

Done when: a Slack task ends with an evidence card and a torn-down preview on `compose-local`; Merge deploys; a failed smoke rolls back on its own.

## Status

- Audit #332: [A01r](A01r-resume-evidence.md) is built with Postgres and a forge twin. Its live restart check is pending. A01b follows for the host head and final rebased revision.

- Last done (2026-11-26): the `Deployer` interface and twin (P1), deploy steps, preview gate, release and automatic rollback in the train (P2), `compose-local` with its recipe lint, run by the `deployer` service under profile `deploy` (P4; #278, #291, #292, #298, #312). Stubs and local git only, none against a real Docker engine.
- Last done (2026-11-26, after a live check on a real engine): the recipe lint is an allowlist (#330) and a release whose stack never becomes healthy rolls back on its own (#353). Both are tested on stubs and a real `docker compose config` render; a Mac re-run (its entry in `docs/plan/live-checks.md` is still pending) found that the render reads other files before the lint, so the recipe is now one file, checked before the render (merged, live check pending: `docs/plan/live-checks.md`).
- Last done (2026-11-26): P6a, the conductor's sweep tears down the preview of a task that ended, went back to work, is blocked or escalated, each under its own time limit (#394); T4 scenarios `deploy-release` and `deploy-rollback`. P4b, the CI job `engine` runs `make engine-test` on a real Docker engine: nine escape recipes refused, a plain recipe up, smoked and down (#396). P6b, `capacity.previews` holds a task in `preview` until a running preview is torn down; `0` means no previews. P6a and P6b: merged, [live check pending](../../live-checks/P6a-preview-teardown.md).
- Last done (2026-11-27, P6c): after a rollback the conductor opens a revert pull request of the merge commit, merges it out of turn once its checks are green and sends the task back to `building` with a `release.rolled_back` finding and no pull request; the repository's train holds meanwhile. A revert that conflicts, a closed revert pull request or failing revert checks post one blocker card and keep the hold; a revert by hand on the base branch lets the task go on. T4 on the twins; merged, [live check pending](../../live-checks/P6c-revert-after-rollback.md).
- Last done (2026-11-27, P6d): a task that waits after acceptance (`human_review`, `handed_off`, `ready`, `merging`) loses its preview on the sweep after `capacity.preview_hours` (24 when unset), counted from its last move out of `acceptance` or into `human_review`; T4 on the twin; merged, [live check pending](../../live-checks/P6d-preview-hours.md).
- Found (2026-11-27): no acceptance job runs. The gate moves a task out of `acceptance` at once and `dispatch.HiddenScenarios` has no caller outside tests, so P5 starts with [P5a](P5a-acceptance-leg.md), then [P5b](P5b-deployments-card-evidence.md), then the live run (P5c). P3 `script` and `external` wait for their first tenant ([decision](../../decisions.md), 2026-11-26).
- Last done (2026-11-28, P5a and P5b): a task in `acceptance` with hidden scenarios and a Verifier gets a read-only acceptance job on its preview; `pass` accepts it and queues one "Ready for acceptance" card with the preview URL, the screenshots and video the runner kept, the job's duration and cost; `return` sends behavior findings to Builder. T4 on the twins; merged, live checks pending ([P5a](../../live-checks/P5a-acceptance-leg.md), [P5b](../../live-checks/P5b-evidence-card.md)).
- Last done (2026-11-29): P5c, the live run on `compose-local`, passed as MVP validation V4 to V6 (`docs/plan/mvp-validation/README.md`), which meets this phase's Done criterion.
- Last done (2026-11-29, P7): the acceptance prompt carries the spec and every owner message, the latest winning; Continue after the Verifier stopped a task resumes its review, or its acceptance through `preview`, on the same head. T4 on the twins and a journey replay; merged, live check pending.
- Last done (2026-11-29, P8): the protected-path dead end of a tenant task is closed from both sides; `AGENTS.md` updates go in a separate pull request (`docs/decisions.md`, 2026-11-29). T4 on the twins; merged, live check pending.
- Next: leftovers only: P6e is proposed; P3 and a preview back on demand are frozen (`docs/plan/focus.md`); live checks P5a (failing-scenario path), P6a, P6c (held second task, conflicting revert) and P6d.
- Open (P6d): a torn-down preview is not brought back on demand yet; the card keeps its dead preview URL.
- Open (P6c): the revert pull request merges on code-host checks alone; design section 7 asks for L1 and L2 on it too, which needs a model-free check job in the worker (the train itself reruns only code-host CI). Proposed: [P6e](P6e-revert-checks.md).

## Items

- [x] P1. `deployapi.Deployer`, the `deploy/fake` twin, `compose-local` in `schemas/project.json`
- [x] P2. Steps `up`, `smoke`, `release`, `rollback`, the preview gate, release through the train with the automatic rollback; on the twin
- [ ] P3. Adapters `script` and `external`; wait for their first tenant
- [x] P4. `compose-local` recipe lint and the `deployer` service; P4b escapes on a real engine in CI
- [x] P5a. The Verifier's acceptance job on the preview; [live check pending](../../live-checks/P5a-acceptance-leg.md)
- [x] P5b. The evidence card; [live check pending](../../live-checks/P5b-evidence-card.md)
- [x] P5c. A live run on `compose-local` (MVP validation V4)
- [x] P6a–P6d. Preview teardown, preview limit, revert pull request, `preview_hours`; live checks pending
- [ ] P6e. [L1 and L2 on the revert pull request](P6e-revert-checks.md) (proposed)
- [ ] Bring a torn-down preview back on demand (open after P6d)
- [x] P7. The Verifier judges against the owner's latest words in acceptance too, and Continue after a Verifier stop runs the Verifier again, not Builder (live check 2026-11-29, sandbox tasks #1031 and #1033); merged, [live check pending](../../live-checks/P7-continue-after-verifier.md)
- [x] P8. A Verifier return that asks for a change on a protected path escalates instead of going to Builder, a second Builder patch on the same protected paths escalates, and the Decision needed card says when the pull request is still a draft (live check 2026-11-29, market-brain #1030); merged, [live check pending](../../live-checks/P8-protected-path-dead-end.md)

## Scope and open work

Built: Verifier role, verdict and the review leg on `fake`; P1 (`deployapi.Deployer`, the `deploy/fake` twin, `compose-local` in `capabilities` of `schemas/project.json`); P2 steps `up`, `smoke`, `release`, `rollback` through `book.deploy_steps` (`internal/control/deploy`), the preview gate in the conductor, release through the train with the automatic rollback, on the twin (the full T4 scenario file is open). Open, in order (design section 17 "Deploy targets", ADR 0014): P3 adapters `script` and `external` (deferred to their first tenant); P4 built, its T6 escapes run on a real engine in CI (P4b); P5 acceptance: [P5a](P5a-acceptance-leg.md) the Verifier's acceptance job with hidden scenarios on the preview, [P5b](P5b-deployments-card-evidence.md) the #deployments card evidence, P5c a live run on `compose-local`; P6 teardown N hours after acceptance (P6a teardown, P6b preview limit, P6c revert PR with the frozen train and P6d teardown after `preview_hours` are built; bringing a preview back on demand is open), the polygon run in `deploy/upgrade.sh` (its live check and tag switch are built). `compose-ssh`, `kubernetes` and `load` wait for their first tenant. Done: on `compose-local` a Slack task ends with an evidence card and a torn-down preview; Merge deploys; a failed smoke rolls back on its own.
