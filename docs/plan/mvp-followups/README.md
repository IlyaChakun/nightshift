# MVP follow-ups

Open work left in the MVP phases 3 to 6 when the MVP closed on 2026-12-04 ([`docs/mvp/README.md`](../../mvp/README.md)). Most items are built and wait only for their live check in [`docs/plan/live-checks.md`](../live-checks.md). Owned by the session given this stream; another session proposes an item as a new file here. Rules and limits: `docs/plan.md`.

Done when: every item below is ticked, or moved to a phase or stream that owns it.

## Status

- Last done: DG2 (the morning digest reaches inbox tenants, held pull requests are not idle; live check pending); X1 and X2 (a liveness property of the conductor under outside events, and seeded faults in the twins; neither found a stuck task or a repeated side effect); K1 before them.
- Next: run the pending live checks of the built items (N9–N27, A0x, P5a–P8), then the unbuilt ones by need of a tenant.
- Open: P3 waits for its first tenant; M4 needs an ADR.

## From Phase 3 — Builder, checks, gates

- [x] X1. `test(flow)`: liveness property, a rapid model of the conductor with outside events (merge or close on GitHub, cancel, CI result, worker death); every task not terminal has a next step or a recorded wait reason; T2; `internal/control/dispatch/liveness_integration_test.go` (one solo task from `queued`; the team profile, preview, the Verifier and several tasks at once are not drawn)
- [x] X2. `test(scenarios)`: seeded faults in the twins (push, PR or merge fails at step N, a worker dies, a limit hits), the seed is printed and replayable, `sometimes` checks that a scenario reaches its state; T5; `internal/control/dispatch/faults_integration_test.go` (one fault per run, on the happy-path and changes-requested scenarios; the deploy scenarios and a push whose reply is lost are not drawn)
- [ ] D2. Small plan tasks go through the stable instance one at a time, each reviewed; its defects get normal PRs
- [ ] D3. Stop hook self-audit (#253 closed; branch `claude/project-thread-itaacy`): reopen after Mac live check

## From Phase 4 — Standards and the document quality loop

- [x] K1. `feat(check): doc-lint finds two ADRs with one number` — parallel tasks of a tenant pick the same next number under different names, and git merges that without a conflict; the finding fails the later PR once it is rebased on the base branch, as `scripts/repo-check.sh` does for this repository; T1.

## From Phase 5 — Lead: planning and support

- [ ] Q1. Wire or remove every schema field in the allowlist of `promises_test.go`, one PR per group (wired: `project.protected`, `tenant.language`, quiet hours #325, `remind_after_hours`, `sla_automerge_hours` and `capacity.previews` (phase 6); owner 2026-11-26: build the rest); the check matches key names, not paths, so a common word hides a gap; command scripts are found by a simple rule (a program with a directory, or a script extension), computed paths must be listed in `protected`
- [ ] Q1b. [Reserve a guaranteed maximum charge before a funded run](Q1a-monthly-credit-pools.md) and reconcile actual spend across tenants and retries.
- [ ] M4. Per-tenant HOME isolation (live check of #310 passed 2026-11-26): the separation is by path only, one uid, so a job can read another tenant's files. Needs a uid per tenant or 0700 directories with separate users; decide with an ADR
- [ ] S1. `feat(runner): one supervisor for every harness` (ADR 0019) — stall, repeat, token and dollar rules on `claude` and `codex` events, group stop, limits per role and tenant; T1. Live on the Mac 2026-11-26 (claude, task #44, limit 200): stopped mid-run at 3960 tokens. Usage arrives once per model message, so one long message overshoots; an estimate from text deltas is later. A stopped run records cost only from a provider `price`. Open until codex runs live (T8)
- [ ] L3a. Carry the start time and priority from an approved Lead spec to every queued task. The CLI door and local Postgres exercise single and multi-task schedules. The [real Lead check](../../live-checks/L3a-lead-task-schedule.md) is open.
- [ ] N9. `fix(chat): no text ack while Lead talks` — an owner message in a Lead thread gets only the 👀 reaction and then Lead's answer (owner, 2026-11-29); a text reply comes only where a button is needed (Edit on a spec card, Revisit on an escalated task) or nobody will answer; T1, T3. Built; [live check pending](../../live-checks/N9-chat-ack-says-who-answers.md)
- [ ] N10. `feat(lead): answer first, show the draft` — Lead answers the owner's questions before its own (rule 9, eval case `answer-before-asking`); a clarifying card carries `draft` (decided, proposed, open; at most 8 lines, 100 words); a spec card lists criteria, non-goals and tasks one per line under bold labels with a divider before the spec; Slack formatting in `text` and `draft`; rule 8 keeps one-task edits out of `memory` (owner, 2026-11-29); T1, T3. Built; [live check pending](../../live-checks/N10-lead-answers-and-draft.md)
- [ ] N11. `feat(gate): the owner chooses who merges` — spec field `merge` (`owner` or `factory`), asked by Lead in the thread and shown on the spec card; `owner` holds the pull request for the owner's Approve in every review mode and blocks the SLA approval; Lead recommends `owner` for plans, designs and docs-only results (owner, 2026-11-29); T1, T3. Built; [live check pending](../../live-checks/N11-owner-chooses-who-merges.md)
- [ ] N12. `feat(chat): a pressed button shows the choice` — after a click is taken, the chat adapter rewrites the clicked card without its buttons and with one line naming the choice and who made it; best effort, before the reply card (owner, 2026-11-29); T1, T2. Built; [live check pending](../../live-checks/N12-pressed-button-shows-choice.md)
- [ ] N13. `feat(chat): the task thread hears of the PR and the merge` — once the pull request is recorded, its link goes to the task's chat thread; when the train or the team merges it, one done line follows before the task moves on; each under a fixed outbox key, so once (owner, 2026-11-29); T1, T4. Built; [live check pending](../../live-checks/N13-thread-hears-pr-and-merge.md)
- [ ] N14. `feat(chat): one status message per task` — from Approve to the merge the task's chat thread shows one status message that the chat edits in place (steps done, the current one with its start time, the steps ahead), and one note when a working step has not moved for 45 minutes; an escalated task shows its step as waiting for the owner's decision, with the journey check `status_stale` (owner, 2026-11-29); T1, T4. Built; [live check pending](../../live-checks/N14-task-status-message.md)
- [ ] N17. [`fix(lead): near misses do not cost a turn`](N17-lead-length-gate-waste.md) — limits are what Lead is asked for, a reply up to a quarter over passes, `understood` and the basis line are cut to fit, bullets and dashes are not words, blank draft lines are layout, a reply only too long goes back once and is then shown, two corrections per owner message, a failed Lead job runs again once, a wrong task graph goes back to Lead; replies of the live run are a test fixture (owner, 2026-12-02); T1, T4. the coverage check ignores task and pull request references, a quote matches without regard to quote marks and may use "…", a role result that misses its schema by a detail is repaired. Built; [live check pending](../../live-checks/N17-lead-near-miss-tolerance.md)
- [ ] N18. [`fix(lead): prepare the first code step`](N18-lead-first-code-step.md) — a `needs_research` stop on the first task of a spec with several tasks goes back to Lead, whose answer is a spec for that task alone; Lead's prompt names the protected paths and the tools `mise.toml` pins, and a spec that gives Builder a protected change goes back once, then shows the paths on the card (owner, 2026-12-02); T1, T4. Built; [live check pending](../../live-checks/N18-lead-first-code-step.md)
- [ ] N19. [`fix(lead): ask together, write documents to the rules`](N19-lead-asks-together.md) — up to three questions in one message, the others as `Open:` draft lines with a proposed answer; `roles/lead.md` states the ADR and PRD doc-lint rules, kept in step by a test; T1. Built; [live check pending](../../live-checks/N19-lead-asks-together.md)
- [ ] N20. [`feat(summary): Lead quality numbers`](N20-lead-quality-numbers.md) — one query over the book: spec cards, clean specs, Edits, Revisits, escalations, Lead jobs sent back, shown as one line in the status, the digest and `counters` (owner, 2026-12-02); T1, T3, T4. Built; [live check pending](../../live-checks/N20-lead-numbers.md)
- [ ] N22. [`feat(lead): a basis names files that exist`](N22-basis-names-real-files.md) — a path in `basis.checked` or `adr_paths` must exist at the base commit or come with the reply: one send-back, then a card line; T1, T4. Built; [live check pending](../../live-checks/N22-basis-paths.md)
- [ ] N24. `fix(lead): records before Builder` — source: the live checks of 2026-12-03 (N19 step 2, N22 step 1) and market-brain task 1045. A patch blocked by `dependency.no-research-record` goes back to Lead at once with the package names, or escalates; Builder gets no round on it. Lead writes the build-vs-buy ADR itself and names each package as its manifest does (`roles/lead.md`, skill `build-vs-buy`). An answer that picks a card's option by number is not an uncovered owner number. The basis-path check logs its line when a reply names no path; T1, T4. Built; [live check pending](../../live-checks/N24-records-before-builder.md)
- [ ] N25. [`fix(builder): kept work on the current base`](N25-kept-work-on-current-base.md) — kept work that still applies moves onto the current main, so the worktree and `project.yaml` come from one commit; the runner skips a listed instruction file the checkout lacks with a warning (market-brain task 1045); T1, T4. Built; [live check pending](../../live-checks/N25-kept-work-on-current-base.md)
- [ ] N26. [`fix(cancel): close the task's pull request`](N26-cancel-closes-pr.md) — the preview sweep closes the open pull request of a task canceled in the last 7 days, with a comment; the branch stays (market-brain task 1068); T2, T4. Built; [live check pending](../../live-checks/N26-cancel-closes-pr.md)
- [ ] N27. [`fix(checks): a conflicting pull request goes back to Builder`](N27-conflicting-pr-back-to-builder.md) — a pull request the code host calls conflicting, with no check reported, gets a `pr.conflict` finding; Builder's round starts on the current main with the branch's change applied three-way and resolves the markers (market-brain task 1068); T1, T4. Built; [live check pending](../../live-checks/N27-conflicting-pr-back-to-builder.md)

## From Phase 6 — Verifier, preview, production

- [ ] P3. Adapters `script` and `external`; wait for their first tenant
- [ ] P6e. [L1 and L2 on the revert pull request](P6e-revert-checks.md) (proposed)
- [ ] Bring a torn-down preview back on demand (open after P6d)

## From the MVP validation (proposed)

- [ ] CS1. [Run the real compose stack in CI](CS1-ci-compose-smoke.md); job `stack` runs `make drill`, the task through a preview is not built
- [ ] CP1. [Compose paths resolve from the repository root](compose-paths-from-repo-root.md)
- [ ] DG1. [Upgrade check pull requests out of "no recorded review"](digest-upgrade-check-prs.md)
- [ ] DG2. `fix(digest): the morning digest reaches inbox tenants` — the digest is queued for `inbox` tenants as for `slack-app` (the welcome stays Slack-only), and pull requests labelled `parked` or `on-hold` are counted, not listed as idle (retro 2026-12-19); T1. Built; [live check pending](../../live-checks/DG2-digest-on-inbox.md)
- [ ] EV1. [The evidence card shows the screenshots](evidence-images-in-chat.md)
