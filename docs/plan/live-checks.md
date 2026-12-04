# Live checks — merged work that has not run on a real stack

Merged work that still needs a real-stack check is reported as "merged, live check pending". Start with the earlier entries below, then open the [individual checks](../live-checks/) in plan order.

## How to use

- Add each new check as `docs/live-checks/<plan-id>-<topic>.md`. Link its plan item and source, give the run and expected result, and record `Status: pending`. Keep its plan item at `State: open`.
- Run on the named real stack. Keep evidence files under `~/nightshift-evals/`.
- Record `Status: passed <date>, <evidence>` or `Status: failed <date>, <evidence>, fix: <plan item or PR>` in that check's file. Leave it pending without evidence. Mark the plan item done after its live criterion passes.
- For entries already listed below, update their existing status in place; once one passes, move it to the passed file named at the end.
- Each check file has one `Where:` line: `ci` (a job of `verify.yml` runs it), `stack`, `model` or `outside`. Run in CI: the `stack` job (`make drill`, `make smoke`) re-proves `A7-worker-book-isolation`, `J6-conductor-wakes`, `K3-task-outcomes`, `G5-shutdown-reason`, `A04-attempt-isolation`, `A03b-atomic-verdict` and `A06a-single-verifier-finding-writer` and `A03a-durable-dispatch-decisions`. Pending 55 on 2026-12-03 (estimate): `stack` 13, `model` 20, `outside` 22, `ci` 0. Details: [J15](journeys/J15-live-check-gap.md).

## Pending

Individual checks added 2026-11-29: [`I8-remote-door-claude-ai.md`](../live-checks/I8-remote-door-claude-ai.md), [`V4-door-task-slack-thread.md`](../live-checks/V4-door-task-slack-thread.md), [`V6-digest-health-review-plan.md`](../live-checks/V6-digest-health-review-plan.md), [`V1-upgrade-in-quiet-hours.md`](../live-checks/V1-upgrade-in-quiet-hours.md), [`V1-upgrade-preview-slot.md`](../live-checks/V1-upgrade-preview-slot.md), [`I10-door-decisions.md`](../live-checks/I10-door-decisions.md) (passed on tag .5 but the claude.ai question), [`N9-chat-ack-says-who-answers.md`](../live-checks/N9-chat-ack-says-who-answers.md), [`N10-lead-answers-and-draft.md`](../live-checks/N10-lead-answers-and-draft.md), [`N11-owner-chooses-who-merges.md`](../live-checks/N11-owner-chooses-who-merges.md), [`N12-pressed-button-shows-choice.md`](../live-checks/N12-pressed-button-shows-choice.md), [`N13-thread-hears-pr-and-merge.md`](../live-checks/N13-thread-hears-pr-and-merge.md), [`R3-patch-apply.md`](../live-checks/R3-patch-apply.md), [`N14-task-status-message.md`](../live-checks/N14-task-status-message.md), [`J2-journeys-before-upgrade.md`](../live-checks/J2-journeys-before-upgrade.md), [`P7-continue-after-verifier.md`](../live-checks/P7-continue-after-verifier.md), [`P8-protected-path-dead-end.md`](../live-checks/P8-protected-path-dead-end.md). Run on tag .5 (2026-11-29): N11 and N13 passed; R3, N10, N14, C10 (partial), C11 in part; N9 and N12 not run (each file has its status). From the validation of 2026-12-04: [`D2-worker-reaps-orphans.md`](../live-checks/D2-worker-reaps-orphans.md), [`D3-role-briefs-own-repository.md`](../live-checks/D3-role-briefs-own-repository.md).

Added 2026-12-02: [`P7b-continue-fresh-budget.md`](../live-checks/P7b-continue-fresh-budget.md), [`N17-lead-near-miss-tolerance.md`](../live-checks/N17-lead-near-miss-tolerance.md), [`N18-lead-first-code-step.md`](../live-checks/N18-lead-first-code-step.md), [`C14-declared-dependencies.md`](../live-checks/C14-declared-dependencies.md), [`N19-lead-asks-together.md`](../live-checks/N19-lead-asks-together.md), [`J4-check-tenant-roles.md`](../live-checks/J4-check-tenant-roles.md), [`J6-conductor-wakes.md`](../live-checks/J6-conductor-wakes.md), [`K9-split-spec-carries-spec.md`](../live-checks/K9-split-spec-carries-spec.md), [`K8-intent-line.md`](../live-checks/K8-intent-line.md), [`C15-work-instance.md`](../live-checks/C15-work-instance.md), [`K2-planned-step.md`](../live-checks/K2-planned-step.md), [`K3-task-outcomes.md`](../live-checks/K3-task-outcomes.md), [`N21-lead-cases.md`](../live-checks/N21-lead-cases.md), [`J12-stack-checks-in-subdirectories.md`](../live-checks/J12-stack-checks-in-subdirectories.md), [`N20-lead-numbers.md`](../live-checks/N20-lead-numbers.md), [`N21-lead-cases.md`](../live-checks/N21-lead-cases.md), [`N22-basis-paths.md`](../live-checks/N22-basis-paths.md), [`K4-door-search-memory.md`](../live-checks/K4-door-search-memory.md), [`K5-earlier-work-in-prompts.md`](../live-checks/K5-earlier-work-in-prompts.md), [`K6-factory-lessons.md`](../live-checks/K6-factory-lessons.md), [`CH1-ci-job-history.md`](../live-checks/CH1-ci-job-history.md), [`K7-notes-as-documents.md`](../live-checks/K7-notes-as-documents.md), [`CH2-ci-numbers-and-shadow-signals.md`](../live-checks/CH2-ci-numbers-and-shadow-signals.md), [`J13-upgrade-reruns.md`](../live-checks/J13-upgrade-reruns.md); 2026-12-03: [`N23-spec-card-after-edit.md`](../live-checks/N23-spec-card-after-edit.md), [`N24-records-before-builder.md`](../live-checks/N24-records-before-builder.md), [`J14-interrupt-and-doctor.md`](../live-checks/J14-interrupt-and-doctor.md), [`N25-kept-work-on-current-base.md`](../live-checks/N25-kept-work-on-current-base.md), [`K10-technical-decisions.md`](../live-checks/K10-technical-decisions.md), [`J16-ci-log-to-builder.md`](../live-checks/J16-ci-log-to-builder.md), [`W9-ui-validation-fixes.md`](../live-checks/W9-ui-validation-fixes.md), [`B1-drained-switch.md`](../live-checks/B1-drained-switch.md), [`B2-ui-only-update.md`](../live-checks/B2-ui-only-update.md), [`B3-shared-subscription-session.md`](../live-checks/B3-shared-subscription-session.md); 2026-12-04: [`N26-cancel-closes-pr.md`](../live-checks/N26-cancel-closes-pr.md), [`N27-conflicting-pr-back-to-builder.md`](../live-checks/N27-conflicting-pr-back-to-builder.md), [`E1-environments-config.md`](../live-checks/E1-environments-config.md), [`E2-environment-projects.md`](../live-checks/E2-environment-projects.md), [`E2b-deployments-recorded.md`](../live-checks/E2b-deployments-recorded.md), [`E3-promotion.md`](../live-checks/E3-promotion.md), [`E3b-promotion-card.md`](../live-checks/E3b-promotion-card.md), [`E4-deploy-failure-task.md`](../live-checks/E4-deploy-failure-task.md), [`E5-what-runs-where.md`](../live-checks/E5-what-runs-where.md), [`E6-deploy-strategy-task.md`](../live-checks/E6-deploy-strategy-task.md), [`W11-web-chat-door.md`](../live-checks/W11-web-chat-door.md), [`E7a-first-deploy-card.md`](../live-checks/E7a-first-deploy-card.md).

### `deploy/upgrade.sh` accepts one-shot services

- What: a service that exited with 0 is not a failed upgrade (#326, reads `.ExitCode`).
- Run: `deploy/upgrade.sh` on the stable instance, with its one-shot services present.
- Expect: the upgrade ends green; a service that exited non-zero still fails it.
- Status: pending. Partly run 2026-11-26: the upgrade to `factory-stable-2026-11-26.4` (cc74a5f) ended green with its one-shot services present (`~/nightshift-evals/2026-11-26/upgrade-cc74a5f.log`). Run again 2026-11-28 on a4dc6b8: `grafana-login` exited 0 and the upgrade passed (`~/nightshift-evals/2026-11-28/V1-oneshots.txt`). Not run: a service that exits non-zero.

### Review reminder

- What: `review.remind_after_hours` (#331).
- Run: set `[1]` on a test tenant and leave one pull request waiting.
- Expect: one reminder card after about an hour; inside quiet hours it arrives when the window ends.
- Status: failed 2026-11-26 on 8171d5e, `~/nightshift-evals/2026-11-26/reminder-result.txt`: no card arrived for a task that has no chat thread, and the reminder was still recorded as sent; fix: #376, re-run with the entry "Review reminder without a chat thread" below.

### SLA auto-merge

- What: `review.sla_automerge_hours`, off unless the tenant sets it (#331).
- Run: on a test tenant only, set it to 1 and leave one green pull request waiting; leave a second tenant without the key.
- Expect: the first merges itself once after the hour with its gates green; the second never does.
- Status: pending

### Alert counts in the digest

- What: open code-scanning alerts and idle pull requests in "Factory health", and tasks made from them (#319, #328).
- Run: the digest above, beside `gh api repos/<owner>/<repo>/code-scanning/alerts` for the same repository.
- Expect: the counts are equal; no "code-scanning alerts: unknown" line; one task per open alert, none twice.
- Status: pending

### Tracker projection

- What: tasks projected into the tenant's tracker, cancel and priority accepted back (#284; twin only). Drafts stay in Nightshift until the owner approves.
- Run: [project approved tasks to a real tracker](../live-checks/5-tracker-approval.md).
- Expect: one tracker item per task, no duplicate on a retry; both changes reach the book. Needs a tracker account from the owner.
- Status: pending

### Independent reader chain

- What: role `reader` lists what "done" means from the owner's words alone; gaps go on the spec card (#304; phase 5 N6).
- Run: a tenant with a `reader` chain and the planted-misreading eval cases on a real harness.
- Expect: the spec card names what the spec lacks; the cases show whether the reader catches more than Lead alone (decides if it is switched on).
- Status: pending

### Supervisor on `codex`

- What: stall, repeat and token rules on `codex` events (ADR 0019; phase 5 S1, T8).
- Run: one `codex` Builder job with a low token limit.
- Expect: the run stops mid-way and the timeline names the reason.
- Status: pending

### Problem report reproduction

- What: skill `support`, buttons Create task and Not needed (#317; phase 5 N8).
- Run: one problem report in the support channel of a test tenant.
- Expect: a reproduction finding on the card; Create task makes one task.
- Status: pending

### Side effects repeat safely on real GitHub

- What: `OpenPR` returns the open pull request of the branch; hand-over calls repeat (#263, #264; phase 5 R2).
- Run: stop `nightshift` between push and pull request on a test repository, then start it.
- Expect: one pull request, one comment of each kind, no second push error.
- Status: pending

### Several tenants

- What: two tenants at once, the tenants bind mount, the one-click GitHub App creation, the M3 worker state (`docs/plan/tenants/README.md`).
- Run: `nightshift setup` for a second tenant on the Mac, then one task in each at the same time; then the steps of [`M3-two-tenants.md`](../live-checks/M3-two-tenants.md).
- Expect: both reach a pull request; neither job sees the other's checkout, `TMPDIR` or files in `/tmp`.
- Status: pending. M3 steps 2 to 4 passed on one tenant on 2026-12-04 (the check's file).

### Onboarding a new tenant

- What: `tenant init` opens the onboarding PR, `tenant doctor` fails without a blast radius file or CI (tenants C6).
- Run: the steps of [`onboarding-new-tenant.md`](../live-checks/onboarding-new-tenant.md) on a repository with only a README. Then [`C10-how-we-work.md`](../live-checks/C10-how-we-work.md) and [`C11-rules-for-every-project.md`](../live-checks/C11-rules-for-every-project.md) on the same tenant.
- Expect: one draft PR, the doctor passes after the merge, the first task's CI reports.
- Status: pending

### Remote MCP door

- What: a claude.ai connector reaches the door through the tunnel (`docs/plan/doors/README.md` I8, decision 7).
- Run: as [`I8-remote-door-claude-ai.md`](../live-checks/I8-remote-door-claude-ai.md) describes.
- Expect: each connector lists only its own tenant's tasks with a static bearer token; no listener without the profile.
- Status: pending. Passed in part 2026-12-04 from a claude.ai project with one connector per tenant; the 401 answers, the second agent and Codex on the same URL are not run (the check's file has the detail).

### Lead uses the book search and the project memory

- What: `roles/lead.md` names the two prompt parts it is given instead of calling them unavailable (#364).
- Run: on a real Lead, one idea in chat that repeats an earlier task of the tenant; then a question whose answer is a fact on the tenant's memory page (`nightshift memory show <tenant>`). The frozen eval cases do not show this: their prompt carries neither part.
- Expect: the repeated idea gets the earlier task as `duplicate_of` and no spec; the fact from the memory page is used and not asked again.
- Status: pending

### Plan folders in the digest

- What: the digest's plan line reads the `README.md` of each folder under `docs/plan/` (#368).
- Run: `nightshift digest <tenant> --send` on the stable instance, after the upgrade to a commit that holds #368.
- Expect: the plan line names the open parts with the item counts of their files, for one `docs/plan/mvp-followups/README.md` and `docs/plan/ui/README.md`; no item file of a folder is counted.
- Status: pending

### Codex on the owner's ChatGPT plan

- What: provider `codex-sub` (`auth: chatgpt`) runs Builder with a personal access token and no API key (phase 5 S4); also the codex part of S1.
- Run: put the token in `deploy/secrets/harness/CODEX_ACCESS_TOKEN`, add `codex-sub` to `providers.yaml` and as the tenant's first Builder provider, rebuild the worker with `CODEX_VERSION` set, then one sandbox task of `example-solo`; `nightshift status --task <id>`.
- Expect: the job ran on `codex-sub`, usage tokens are recorded, the task reaches `released`; the egress log shows only `chatgpt.com` and `auth.openai.com` for OpenAI; no `OPENAI_API_KEY` or `CODEX_API_KEY` is in the job's environment. Needs a Business or Enterprise workspace token; on a Plus or Pro plan it waits for [S4b](mvp-followups/S4b-codex-plan-login.md).
- Status: pending

### Codex as a door client

- What: Codex reaches one tenant through the remote door (`docs/runbook/connectors.md`).
- Run: the steps of the Codex section of `connectors.md`, in Codex CLI, then the Codex desktop app.
- Expect: `status` lists only that tenant's tasks; a tenant's token on another tenant's path answers 401 (on a release with #516).
- Status: CLI passed 2026-11-29 (codex-cli 0.172.0, both tenants, `~/nightshift-evals/2026-11-29/I8-door.txt`; persistent `codex mcp add` form confirmed by the owner). Pending: the desktop app, the 401 on a release with #516.

### Review reminder without a chat thread

- What: a reminder for a task that has no chat thread goes to the chat named by `people.owner.chat` and is recorded only once it is queued; the SLA notice takes the same route (#376, `internal/control/dispatch/reviewwait.go`). Checked on the fake code host and local Postgres only.
- Run: on a test tenant with `review.remind_after_hours: [1]` and `people.owner.chat` set, `nightshift task add <tenant> "<a small change>"`, and leave its pull request waiting. Then `nightshift status --task <id>`.
- Expect: one reminder card in the owner's chat after the hour (when quiet hours end, if inside them), and one `review.reminded` event on the task after it, not before.
- Status: pending

## Passed

Passed entries move to [`docs/mvp/validation/live-checks-passed.md`](../mvp/validation/live-checks-passed.md); an individual check keeps its result in its own file.
