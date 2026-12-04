# Pending decisions

The one list of questions that wait for the owner. Other documents link here and do not keep their own
lists. Limit: 80 lines.

Each entry has a question, the recommended option, whether it can be undone, and the date it was asked.
Rule (the owner's project instructions, see "Taken"): an entry marked **reversible** that is older than 24 hours is taken
with its recommended option by the session that finds it, recorded in the PR, and moved to "Taken". An
entry about secrets, egress, schemas, gates, the review policy, a new dependency or anything
irreversible is never taken that way.

## Waiting

| # | Question | Recommended | Undoable | Asked |
|---|---|---|---|---|
| 3 | Repository licence | Pick one before outside contributions | no | 2026-11-25 |
| 4 | The commit email in public history | Leave it, or rewrite history (breaks PR refs) | no | 2026-11-25 |
| 5 | Delete branch `test/ci-red` and merged branches | Delete | yes | 2026-11-24 |
| 9 | Security leftovers after #202: CI verdict edge cases that fail closed or are unverified; details in the thread "Harden public repo security" | Handle in a follow-up PR | yes | 2026-11-25 |
| 20 | Lead at `medium` effort while grilling, `high` for the spec turn (you chose `high` for Lead on 2026-11-26) | Yes, after L7a's numbers | yes | 2026-11-26 |
| 21 | Project threads: hand off near ~200k tokens of context (not ~250k; a fresh thread starts near ~93k), and routine threads (relays, status, docs-only PRs, Mac briefs) on Sonnet 5.5 | Yes | yes | 2026-11-26 |
| 22 | A write boundary for Verifier review jobs that does not depend on the CLI's tool settings: a read-only worktree mount and a private HOME and temporary directory per job (ADR 0029 covers acceptance jobs only) | Plan it as a follow-up item | yes | 2026-11-28 |
| 24 | A fourth button "Review as is" on the Decision needed card of an escalated task with an open pull request: mark it ready and move the task to `human_review`, so the owner judges the change past the Verifier's objection (market-brain #1030 stayed a draft). It touches the review gate | Not yet: the card now says "(draft)"; add the button only if the owner wants it | yes | 2026-11-29 |
| 27 | Where a deploy credential lives when the first remote environment comes: with the tenant's CI or GitOps agent where the target has one (the factory holds nothing; starting a CI deploy needs the GitHub App's Actions write permission), else as a file per environment on the instance, read only by that environment's deploy job | That order; each secret and host still asked one by one | yes | 2026-12-04 |

## Taken

- 2026-12-04 (owner, decision card in the thread "Design tenant deploy pipelines and secrets", 10:33 UTC: "Да, только этап 1", "Yes, stage 1 only"): question 26 taken: build tenant environments, stage 1 (a local environment only, deploys without a model, a failed deploy opens a task, a screen of what runs where; ADR 0037, `docs/plan/environments/README.md`). No secret, host or account; stage 2 waits for a tenant with a remote environment.

- 2026-12-03 (owner, project chat 18:07 UTC: "Можно я думаю логи это всегда очень важно", "Yes, I think logs always matter a lot"): `nightshift` may download GitHub Actions job logs from GitHub's log storage (`productionresultssa*.blob.core.windows.net`, the redirect target of `/actions/jobs/{id}/logs`), for the `nightshift` service only; the worker's egress is unchanged (#619, J16). His later idea, tenant log stores such as Splunk, is plan item C16 (`docs/plan/tenants/C16-tenant-log-stores.md`, proposed).

- 2026-12-02 (owner, Mac thread, 17:05 UTC: "Я разрешаю включить слияние без меня кроме защищенных файлов", "I allow merging without me, except protected files"): the tenant `market-brain` merges its own pull requests on green; a change to a protected path still waits for the owner. By the coordinator's account it is applied as `review.mode: off` with protected paths owner-reviewed (not read here). It replaces the entry of 2026-11-29 below (`review.mode: all`).

- 2026-12-02 (owner, project chat 18:09 UTC: research how Lead is checked, "take the decision and improve"; decided by the research thread): Lead gets measured before it gets a second reviewer. Build N20 (Lead numbers from the book), N21 (real misses as graded cases, run and recorded on every Lead change) and N22 (a basis names files that exist), in that order (`docs/plan/phase-5/`). No second model reviews a spec before Approve for now, and the `reader` stays off: on market-brain one spec card of six passed clean, and all five misses were rules of the factory that a prompt fact or a code check covers. Revisit at 10 spec cards with a clean share under 70% and misses of judgment (`docs/research/lead-quality.md`). Lessons from past tasks stay in the knowledge stream (K3, K6).

- 2026-12-02 (owner, 14:31 UTC, relayed by the coordinator): question 25 taken: the install proxy allows `unofficial-builds.nodejs.org`, so a project that pins Node gets its musl build (#552); the root cause and its fix are in #553 (ADR 0030).

- 2026-12-02 (recorded by the audit thread from existing evidence): question 1, the 24-hour rule, stands in the owner's project instructions ("Reversible items there take the recommended option after 24 hours without an answer"); question 23, GitHub auto-merge, is on (`gh api repos/IlyaChakun/nightshift` gives `allow_auto_merge: true`); question 7 is answered live: decisions on market-brain task 1038 came from a claude.ai connector through the tunnel with the actor `mcp-remote:<owner>` (`docs/live-checks/I10-door-decisions.md`).

- 2026-11-29 (coordinator, under the merge rule; it keeps a protection, so it needs no owner): `AGENTS.md` stays a path no Builder patch may touch. Builder names the `AGENTS.md` change a task needs in its pull request summary, and Lead follows up with a separate small pull request that waits for the owner (`standards/industry/all/agents-md.md`). Reason: `AGENTS.md` steers every later agent, so the steered agent must not edit it; the rule "update it in the same pull request" had looped market-brain task #1030 to a spent budget.

- 2026-11-29 (owner, Mac thread, 19:12 UTC: "turn on review of everything in market-brain"): the tenant `market-brain` runs with `review.mode: all`, so every pull request waits for the owner's Approve. Planned follow-up in the thread "Let Lead hold a real dialog in Slack": Lead asks the merge mode per task, and plan, design and docs changes wait for the owner by default.

- 2026-11-28 (owner, Mac thread, 19:46 and 20:12 UTC: "turn review off in the test project", then "I already wrote that"): the sandbox tenant `example-solo` runs test rounds without required human review, so the factory merges after its own Verifier. The instruction stands until the owner revokes it. The human gates were proven live in V4 the same day (tasks #1010 and #1011). The tenant `nightshift` keeps the owner's Approve. Rules for the session that runs the rounds: `.agents/skills/live-validation`.

- 2026-11-28 (owner, in the project chat): the Verifier's acceptance job browses through a pinned Playwright MCP server in the worker image, writing only screenshots to its evidence directory, with no shell or file tools (ADR 0029). The OK covers the new image dependency and the MCP server for this role.

- 2026-11-28 (owner, 12:26 UTC, in the thread "Let the worker reach previews"): the worker reaches previews through a separate `egress-preview` proxy that allows the suffix `*.preview.internal` in the preview subnet only, not a list of exact hosts (ADR 0028, PR #474). Smokescreen cannot reload its list, so exact hosts would restart the proxy on every preview. Caveat: a job of one tenant can open another tenant's live preview on the same instance. Revisit with a per-tenant preview network before the instance serves a tenant that is not the owner's.

- 2026-11-28 (owner, decision card in the thread "Plan live validation to close phase 6"): a rollback a person starts from chat is not in phase 6 or the MVP; no button or command exists for it. Phase 6 Done keeps the automatic rollback on a failed smoke; the manual one moves to design section 23, "Later".

- 2026-11-28 (owner, decision 19): Builder stays on the CLI default model for now; no Sonnet pin and no A/B yet. The polygon has one task (`evals/tasks/greeting`), too few for an A/B. Reopen when the polygon has more tasks.

- 2026-11-26 (coordinator, reversible, 23:43 UTC; the owner may overturn it): the phase 6 deploy adapters `script` and `external` wait for the first tenant that needs them, as `compose-ssh` and `kubernetes` do. Phase 6 Done needs only `compose-local`, and `script` would need a container without the Docker socket and its own egress hosts. Phase 6 goes on with P5 live acceptance.

- 2026-11-26 (owner, in the thread "Run Codex and Claude together on the factory", 18:01 UTC): the personal instance may run `codex` on the owner's ChatGPT plan (`codex-sub`, phase 5 S4). That means a new secret, `CODEX_ACCESS_TOKEN` in `deploy/secrets/harness/`, and two new egress hosts, `chatgpt.com` and `auth.openai.com`. One session at a time, never in CI or for company code; `codex-api` stays the fallback.

- 2026-11-26 (owner, decision 18): a pull request must be up to date with `main` before it merges (`strict_required_status_checks_policy: true` in the `main` ruleset). Two PRs green alone had turned `main` red (#319 with #321, fixed in #327). Cost: every merge waits for a rebase and one more CI run. The owner flips the live ruleset in GitHub; until then the rule is only a habit (merge `origin/main` before merging).

- 2026-11-26 (owner, decision 17): ngrok on the free plan is the tunnel for the remote door of a local instance (the owner's Mac), with our bearer token as the only login and no ngrok OAuth. A deployed instance has its own URL and needs no tunnel. Plan I6 to I8; `docs/research/remote-door-tunnel.md`.

- 2026-11-26 (owner): Lead and Verifier run the strongest model at high effort, and the model must be easy to change per provider and tenant, because other providers name models differently. Built in ADR 0020 (`roles/*.yaml` `model` per harness, tenant `roles`, provider pin). The default is `claude-opus-5-5`: Fable models can bill the subscription's usage credits ([model config](https://code.claude.com/docs/en/model-config), 2026-11-26), so moving to Fable is the owner's call.
- 2026-11-26 (taken by the session, 24-hour rule): the PRD and ADR drafts of a spec go into the task's own pull request (Builder adds them from the approved spec), not into a separate docs PR as design section 22 says. Reason: one reviewable change keeps the documents and the code from drifting, and the quality loop already checks them before the owner sees the card. Reversible; a separate docs PR can come later.
- 2026-11-26 (taken by the session): voice, #support reproduction, M3 part 2, Q1 and Q2 do not block phase 5 Done and stay open in `docs/plan/phase-5/README.md`; the owner's test of the factory comes first.

- 2026-11-26 (taken by the session, `AGENTS.md` lets a session decide a `Dockerfile` change), decision 8: the worker image copies `standards` to `/standards`, read-only like `roles`, so the runner can call rubrics.
- 2026-11-26 (owner, decision 15): the Temporal spike ran; result is no-go, see ADR 0018 and `docs/research/temporal-spike.md`. The branch `spike/temporal-experiment` waits for the owner's word before it is deleted.
- 2026-11-26 (taken by the session, reversible), decision 16: phase 6 items P1 and P2 may start in a parallel thread beside phase 5's long tail (`ns search`, #support, voice); P1 touches no phase 5 file. Later P items still wait for phase 5's Done criterion.
- 2026-11-25 (coordinator), decision 14: plan items X1 (liveness property with outside events: every unfinished task has a next step or a recorded reason to wait; built now as a quality item) and X2 (seeded faults in the twins, after X1) are added, from `docs/prior-art.md`, Antithesis.
- 2026-11-25 (coordinator, reversible design cleanup), plan Q2: the role keys `inputs`, `fresh_context` and `on` are removed
  from `schemas/role.json` and the role files. No code read them: triggers are wired in the conductor and what a role
  sees is fixed in `jobsapi`. Design section 6 says so and narrows "a role is config" to access, skills, schema and limits.

- 2026-11-25 (taken by the session, 24-hour rule), decision 6: `skills/vendor.yaml` starts with the four skills the
  roles name that passed reading and a licence check (`obra/test-driven-development`,
  `obra/verification-before-completion`, `sentry/code-review`, `sentry/find-bugs`). Left out: `playwright/playwright-cli`
  (runtime `npm install`) and the Go, Python and security sets, which design section 12 selects on the polygon.

- 2026-11-25 (taken by the session, 24-hour rule), decision 11: PR #85 (dev-process batch) was already merged by the
  owner on 2026-11-25 08:38 UTC, so nothing is left to approve.
- 2026-11-25 (owner, 19:34 UTC), decision 13: the `deployer` job may control the Docker engine on the owner's
  Mac for `compose-local`, behind the compose-file guard (no privileged mode, host mounts or Docker socket;
  loopback-only ports; CPU and memory limits), with a `preview` network and exact preview hosts in egress
  (ADR 0014). The code waits for phase 6 (plan P4).

- 2026-11-25: the install host list in `deploy/egress-install-acl.yaml` is confirmed, with
  `downloads.sqlc.dev`, `registry.npmjs.org` and `tuf-repo-cdn.sigstore.dev`; Java and Rust
  hosts are asked per instance.
- 2026-12-02 (owner): `unofficial-builds.nodejs.org` joins that list. A project with
  `lockfile = true` and no `mise.lock` makes `mise install` lock seven platforms, and Node's
  `linux-*-musl` entries live only there; the worker still runs the glibc build from `nodejs.org`.
- 2026-11-25: of this repository the factory may merge alone only plain documents under
  `docs/` (`low`, up to 80 lines); the rest waits for a person
  (`.nightshift/blast-radius.yaml`). Reason: it is one binary that holds every secret, and
  three review passes kept finding files outside the obvious gate folders that switch off a
  check or instruct an agent. Taken by the session (strengthening, reversible): widen it when
  the factory has its own independent review and a narrower split is proven.
- 2026-11-25 (owner, 19:15 UTC): a Mac session merges its own PRs itself, under a narrow allow rule
  `Bash(gh pr merge *)` and a `PreToolUse` hook that refuses unless checks are green, no protected path
  is touched and the review label is set; a cloud thread never merges a Mac session's PR. The Mac thread
  implements the rule and the hook (see docs/runbook/repository.md, "Merge from a Claude Code session").
- 2026-11-25 (owner, 19:20 UTC): the owner's own instance keeps running the factory on his
  subscription (`claude-sub`); it is his factory. The model credential stays a per-instance option
  (`claude-sub` token, `claude-api` key, `codex-api` key; docs/setup.md, step 2), so other operators choose
  for themselves. Builder keeps the wait-then-fallback chain of ADR 0012; no separate API pool is added.
