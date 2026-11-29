# Stream — several tenants and agent-made configuration

Owned by the session working on this stream; another session asks it and does not edit this file. Rules and limits: `docs/plan.md`.

Done when: one instance builds several projects at once; an agent configures a tenant through files and a PR (ADR 0015).

## Status

- Last done: C1, C2, M1, M2, M4, M5; M3 is built (each attempt has its own checkout, `TMPDIR` and agent HOME per tenant; the agent's files in `/tmp` go after each job). Merged, live check pending.
- Also built: C6 (onboarding PR from the interview's drafts), C7 (health tasks leave a new tenant's PRs alone, welcome note) and C10 (the "how we work" interview, `docs/how-we-work.md` in every role's instructions); live check pending.
- Also built: C11 (rules every project gets from its first task, `standards/industry/all/`); live check pending.
- Next: M3b and M3c, before the first tenant of another person; the owner's own second project does not wait for them.
- Not verified live: two tenants at once (with the M3 checks), the tenants bind mount, the one-click GitHub App creation.

## Items

One instance builds several projects at once; an agent configures a tenant through files and a PR. One item per PR, in order. The phase 5 thread owns `roles/` and `lead.go`; none of these edit them.

- [x] C1. `feat(cli): nightshift config validate` — instance, providers, tenants and (`--repo-dir`) `.nightshift/` files against `schemas/`, plus references (providers, skills, packs, repos); no secrets or network; T1, T3
- [x] C2. `docs(skills): own skill configure-tenant` — stack, skills, Lead instructions, gates, review mode via files and a PR, with C1 and `tenant doctor`; never secrets, `deploy/` or egress; runbook updated
- [ ] C6. `feat(cli): tenant init opens the onboarding PR` — without `--discover`: validates the interview's drafts as the repository would look after the PR, writes `tenant.yaml`, proposes the blast radius file, `AGENTS.md`, `LEARNINGS.md` and a CI draft a person commits; `tenant doctor` fails on a missing blast radius file or CI; T1, end-to-end test on twins. built; [live check pending](../../live-checks/onboarding-new-tenant.md)
- [ ] C9. `fix(check): run only the stacks a checkout has; an environment failure is not Builder's` — a listed stack's tools run once a `detect` file exists before or after the patch, `tenant doctor` warns until then; a tool that failed for the network, registry or disk blocks as `<tool>.environment`, and only such findings stop the task for a person instead of a Builder round; T1. built; [live check pending](../../live-checks/onboarding-new-tenant.md)
- [ ] C7. `fix(periodic): health tasks and a welcome for a new tenant` — an idle PR gets no task when labelled `on-hold` or `parked`, opened before a person's first task, or with green or running CI; code reads CI and the task carries the failing checks (Builder has no code-host access); one welcome note in a new tenant's planning channel; T1, T3. built; [live check pending](../../live-checks/onboarding-new-tenant.md)
- [ ] C10. `feat(onboard): the "how we work" interview` — the `onboard-tenant` skill asks one question per section of `templates/how-we-work.md` (scope and what is not wanted, code quality, tests, documents and notes, language, clarifying, merging), each with a default; `tenant init` puts the answers into the onboarding PR as `docs/how-we-work.md` and refuses a missing section, an unanswered question or a file not listed in `project.yaml: instructions`, so every role reads it; `tenant doctor` warns without it; T1, T3. built; [live check pending](../../live-checks/C10-how-we-work.md)
- [ ] C11. `feat(standards): rules every tenant gets from its first task` — cards in `standards/industry/all/` reach every role's checklist whatever the project's stacks, without a copy in the tenant: a current `AGENTS.md` index, documents by kind, notes in `LEARNINGS.md`, and a strict quality bar for any language (formatter, linter, type checker, tests in `verify`); the onboarding `AGENTS.md` draft has their sections; T1, T3. built; [live check pending](../../live-checks/C11-rules-for-every-project.md)
- Proposed: [C4](C4-self-service-onboarding.md) self-service onboarding from the App installation, [C5](C5-tenant-artifact-language.md) a docs language per tenant, [C8](C8-settings-in-the-repository.md) which tenant settings may live in the tenant's repository.
- [x] M1. `feat(dispatch): capacity.tasks per tenant` — a queued task over the cap stays `queued`; a freed slot goes to the first queued task; T1, T3
- [x] M2. `feat(book): claim fairly across tenants` — oldest job of the tenant with the fewest running jobs per `budget.weight`, a provider's `concurrency` enforced at the claim under a lock, expired leases swept there (#250); one conductor loop per tenant, one tenant per repository; T2, T3.
- [ ] M3. `feat(runner): isolate worker state between tenants` — no checkout outlives its job, planted links not followed; a HOME per tenant (`/home/agent/tenants/<tenant>`); a short `TMPDIR` per attempt in `/tmp` (`/tmp/ns-<attempt>`, mode 0700), removed with the checkout; the agent's entries in the shared `/tmp` removed after each job and at start; T6. Mirrors: the agent cannot enter `/repos/<owner>` (A7 live check). built; [live check pending](../../live-checks/M3-two-tenants.md)
- [ ] M3b. `feat(runner): one agent uid per tenant` — before the first tenant of another person: all tenants run as uid 20001, so one tenant's job can read another's HOME; give each tenant its own uid, keep the harness credentials readable by it; T6 with two tenants
- [ ] M3c. `feat(deploy): toolchain data the agent cannot write` — before the first tenant of another person: mise data under the agent HOME is writable by the agent, so one tenant's job could change a tool another tenant's job runs; install as another user and give the agent read-only access; T6
- [ ] M3d. Several worker replicas on one `/work` (ADR 0025): only when a second replica is configured
- [ ] M3e. `fix(runner): nothing of the agent outlives its job` — before the first tenant of another person: stop the agent user's processes left after a job (a Gradle daemon, `nohup`), which keep writing to `/tmp`; clear the agent's files in the toolchain service's `/tmp` too (review of M3)
- [x] M4. `feat(config): code-host credential per tenant` — `deploy/secrets/tenants/<name>/github_token`, instance fallback; `docs/secrets.md`; T1
- [x] M5. `docs(runbook): several projects on one laptop` — add a tenant (restart); raise `claude-sub` `concurrency` in `providers.yaml` within `weekly_share`, and a check that the sum of tenants' demand fits it. Later: reload without restart, a per-tenant provider share, MCP write tools through PRs only
