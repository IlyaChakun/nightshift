# Nightshift — software factory design

> Nightshift is a standalone product with its own `nightshift` repository, versions and plan. One codebase and one set of images run in separate instances, for example a **personal** instance (the owner's own projects) and a **work** instance (employer projects). This document describes only the core: concrete projects are configured through their own packs and are never named here (section 17).
> Principle: keep it simple. Everything the factory can start without goes to "Later". "The owner" is the tenant's `owner` role; where other people (`approvers`) approve something, the text says so.

## Summary

Nightshift is a governed, knowledge-driven, self-improving software factory that turns an authorized idea from chat into a reviewed, tested change that reaches production on a person's button. Three agents (Lead, Builder, Verifier) work behind deterministic gates written in code; Postgres is the single book of record.

This file is the overview: the vision, the map of planes and the decisions that span them. Each plane has its own file under `docs/design/`, and section numbers are unique across all files, so "design section N" always points to one place. Start with section 0 for the decisions, section 22 for the phases and section 17 for how a project plugs in.

## Contents

- [26. Vision and plane map](#26-vision-and-plane-map)
- [0. Decisions at a glance](#0-decisions-at-a-glance)
- [1. What it is and who it is for](#1-what-it-is-and-who-it-is-for)
- [2. Principles](#2-principles)
- [3. Architecture of the first version](design/07-data-foundation.md#3-architecture-of-the-first-version)
- [4. Components](#4-components)
- [5. Stack and tools](design/03-execution.md#5-stack-and-tools)
- [6. Roles](design/03-execution.md#6-roles)
- [7. Task flow](design/02-control.md#7-task-flow)
- [8. Quality loop before a human](design/05-assurance.md#8-quality-loop-before-a-human)
- [9. Standards: where they live and how they change](design/05-assurance.md#9-standards-where-they-live-and-how-they-change)
- [10. Self-improvement: how the factory fixes itself](design/06-evolution.md#10-self-improvement-how-the-factory-fixes-itself)
- [11. Engineer in the loop: design and code review](design/05-assurance.md#11-engineer-in-the-loop-design-and-code-review)
- [12. Models and harnesses](design/03-execution.md#12-models-and-harnesses)
- [13. Search](design/04-knowledge.md#13-search)
- [14. Data and logs: what lives where](design/07-data-foundation.md#14-data-and-logs-what-lives-where)
- [15. Doors and control panel](design/01-experience.md#15-doors-and-control-panel)
- [16. Security](design/08-security.md#16-security)
- [17. Core and customization: packs, tenant, project](design/09-customization.md#17-core-and-customization-packs-tenant-project)
- [18. Things to keep in mind](#18-things-to-keep-in-mind)
- [19. What we take from each source](#19-what-we-take-from-each-source)
- [20. Testing the factory and evals](design/10-testing.md#20-testing-the-factory-and-evals)
- [21. Implementation start](design/00-roadmap.md#21-implementation-start)
- [22. Phases](design/00-roadmap.md#22-phases)
- [23. Later](design/00-roadmap.md#23-later)
- [24. Where concrete projects are described](#24-where-concrete-projects-are-described)
- [25. Open questions](design/00-roadmap.md#25-open-questions)
- [27. Signals, metrics and diagnostics](design/11-observability.md#27-signals-metrics-and-diagnostics)
- [28. Knowledge scopes: factory and tenant memory](design/04-knowledge.md#28-knowledge-scopes-factory-and-tenant-memory)
- [29. Capabilities as compositions](design/12-capabilities.md#29-capabilities-as-compositions)

## 26. Vision and plane map

**Vision.** Nightshift aims to be a governed, knowledge-driven, self-improving engineering platform that turns authorized product intent into software that is independently verified and operated. Today it delivers one bounded task at a time through agents behind deterministic gates, with the owner's or the team's authority as designed. The life cycle below keeps the two apart: a "Direction" entry is not adopted until a plan item names it, even when the map shows it.

| Stage | Today | Direction |
|---|---|---|
| Intent | An idea or task in chat; Lead questions it in the `grilling` state before any work (section 7) | Objective management: a measurable outcome that Control splits into tasks and tracks to its result; no research yet |
| Product understanding | The project memory page of owner facts; PRDs and decisions in the project repository, not indexed; no product or component description (sections 13, 28) | Product intelligence: a tenant-scoped product charter ([PR #340](https://github.com/IlyaChakun/nightshift/pull/340)) |
| Spec and build | Lead's spec on the owner's Approve; Builder in the worker (sections 6, 7) | Change impact analysis ([PR #344](https://github.com/IlyaChakun/nightshift/pull/344)) |
| Verify and accept | The quality loop, Verifier and the review policy (sections 8, 11) | |
| Release | The merge train and production on a person's button, with rollback (section 7) | |
| Operate | Smoke and health checks after a release, the watchdog (section 27) | Production intelligence ([PR #346](https://github.com/IlyaChakun/nightshift/pull/346)) |
| Learn | Findings are recorded; the fix ladder and nightly learn are not built (section 10) | Controlled experiments ([PR #350](https://github.com/IlyaChakun/nightshift/pull/350)), cross-tenant promotion ([PR #351](https://github.com/IlyaChakun/nightshift/pull/351)) |

The factory is built in planes. Each plane owns one kind of responsibility, its state and the rules for changing that state; ADR 0026 records the planes and the rules, and architecture tests that enforce them come next (stream `docs/plan/architecture/`).

- **State.** One Postgres holds the book, but a shared store is not a shared right to write. Others change a plane's state only through its commands, read it through scoped queries or read models, and a read model never authorizes anything. The worker has no access to the book; it talks to `nightshift` only through the jobs API.
- **Dependencies.** A narrow interface owned by the consumer stands at each boundary of behavior, authority or replaceable infrastructure. Value types, protocol messages and pure functions may be imported directly where the import direction allows. `cmd/nightshift` wires the concrete adapters. An import rule is checked statically; a runtime right (who may write, merge or release) is checked by integration and negative tests.

```mermaid
flowchart TB
  people["People and agents<br/>Slack · terminal · MCP client · tracker"]
  exp["Experience<br/>doors, control panel"]
  obs["Observability<br/>read models, metrics, health"]
  ctl["Control<br/>task state machine, dispatcher, merge train<br/>direction: objectives"]
  exe["Execution<br/>worker, roles, harnesses, stacks"]
  kno["Knowledge<br/>search, memory scopes, documents<br/>direction: product intelligence"]
  asr["Governance and assurance<br/>quality loop, gates, standards, review"]
  data[("Data foundation<br/>Postgres: book, River queue, outbox, search")]
  evo["Evolution loop<br/>lessons, audits, proposals"]
  people --> exp
  exp -- commands --> ctl
  ctl -- jobs --> exe
  exe -- results through the jobs API --> ctl
  ctl -- asks for a verdict --> asr
  ctl -- scoped context --> kno
  ctl & asr & kno -- own their state in --> data
  exp & ctl -- read --> obs
  obs -. reads .-> data
  data -. findings and metrics .-> evo
  evo -. pull requests through the same gates .-> asr
```

Observability is a plane of its own: signals, metric definitions, read models and health; it decides nothing. Security (section 16) and customization (section 17) cut across every plane; configuration resolves along one axis: core, packs, instance, tenant, project, task.

| Plane | File | Sections | Packages today | Planned |
|---|---|---|---|---|
| Experience | [01-experience.md](design/01-experience.md) | 15 (doors, panel, web UI) | `mcpdoor`, `adapters/chat`, `adapters/tracker` | the read API and the `ui` app (ADR 0034) |
| Observability | [11-observability.md](design/11-observability.md) | 27 | `summary` | the "Direction" column of section 27 |
| Control | [02-control.md](design/02-control.md) | 7 | `internal/control/*`, listed in its `AGENTS.md` | objective management (direction) |
| Execution | [03-execution.md](design/03-execution.md) | 5, 6, 12 | `runner`, `jobsapi`, `harness`, `gitops`, `toolchain`, `stack`, `skills`, `deployer` | |
| Knowledge | [04-knowledge.md](design/04-knowledge.md) | 13, 28 | `search`, `memory` | the "Direction" table of section 28, product intelligence among it |
| Governance and assurance | [05-assurance.md](design/05-assurance.md) | 8, 9, 11 | `check`, `policy`, `standards`, `rubric`, `deps` | provenance of changes on the book: research in [PR #369](https://github.com/IlyaChakun/nightshift/pull/369) |
| Evolution loop | [06-evolution.md](design/06-evolution.md) | 10 | `learn` | |
| Data foundation | [07-data-foundation.md](design/07-data-foundation.md) | 3, 14 | `book` | a tenant data catalog and lineage adapter, with the first tenant that needs it |
| Security | [08-security.md](design/08-security.md) | 16 | rules in every plane | |
| Customization | [09-customization.md](design/09-customization.md) | 17 | `config`, `onboard`, `adapters`, stack packs under `stacks/`, tenant packs | |
| Testing and evals | [10-testing.md](design/10-testing.md) | 20 | `evals`, `testutil`, `evals/` | |
| Capabilities (a map, not a plane) | [12-capabilities.md](design/12-capabilities.md) | 29 | none: parts live in their planes | the examples of section 29 |
| Roadmap (not a plane) | [00-roadmap.md](design/00-roadmap.md) | 21, 22, 23, 25 | none | the phases of section 22 and the items of `docs/plan.md` |

Folder names under `internal/` follow the planes: `experience`, `control`, `execution`, `knowledge`, `assurance`, `evolution`, `data`, `customization`, `observability`, `testing`; composition roots are `cmd/nightshift` and the adapter selector `internal/adapters`. Packages are mapped by their purpose today; `dispatch` still spans planes. The dependency audit checks the map against the imports before any package moves. Adapters belong to the plane they serve.

## 0. Decisions at a glance

| Question | Decision |
|---|---|
| What it is | An autonomous software factory (dark factory): idea in chat → spec → code → checks → preview → card with evidence → production on the owner's button |
| People | `owner` decides and does not write code; `approvers` approve specs and PRs (in `solo` the owner, in `team` the team under the repository rules) (section 11) |
| Instance and tenant | An instance is a trust boundary (`personal` or `work`: own providers, secrets, book, logs). A tenant is a project inside it; its `governance: solo \| team` says who approves and whether the factory merges (sections 7, 11, 17) |
| Customization | One core; packs, tenant and project layers configure it; the core is tested on synthetic tenants (section 17) |
| Quality before a human | Standards → linters and tests → change metrics → rubrics → Verifier (section 8) |
| Human review | Specs ask; PRs and documents use `all` / `blast_radius` / `off` with an autonomy ladder (section 11) |
| Control | Slack channels and the Home tab; the same thread from a terminal or an MCP client; Grafana for diagnostics (section 27) |
| Self-improvement | Every mistake is a `finding`; nightly learn proposes the cheapest fix as a PR (section 10) |
| Startup and book | One `docker compose up`, no exposed ports; Postgres is the source of truth, chat and tracker are projections (section 3) |
| Roles | Lead, Builder, Verifier and the nightly learn job; a role is YAML, the rest is Go (section 6) |
| Agents and vendors | Every role runs through a harness adapter; a provider is a line of config (section 12) |
| Testing | Factory code without models ($0); agent quality by evals, $60 per month cap (section 20) |
| Rhythm | Artifacts in English, chat may be Russian; night 22:00–09:00 works silently, morning digest |
| Budget and place | Personal instance: a subscription with its API credits, on the operator's machine, later a VM. Work instance: the company's API keys and infrastructure, never next to a personal one |

## 1. What it is and who it is for

**Who it is for.** A developer who runs personal products and also works in a team. In the personal instance the factory does everything up to production, on the owner's button. At work it takes a task to a PR that is ready for team review, with evidence; the team merges and deploys with its own process.

**What it looks like.** The owner writes or dictates an idea in `#planning`. Lead studies the code and practices, asks at most three questions at a time, argues if the idea is weak, and prepares short PRDs and ADRs with diagrams. The documents pass the quality loop (template, doc-lint, LLM rubrics) and only then reach the owner with "Do you want to review?" and the buttons Approve / Review / Edit / Reject. After Approve, Builder writes code until the checks are green; Verifier checks the code and runs hidden scenarios on preview. If the PR falls under the review policy, the owner is mentioned in Slack. `#deployments` receives a card: links, video, screenshots, numbers, and the buttons Merge to Prod / Rollback. At work the path is the same up to review, but it ends in the `handed_off` state: a PR with evidence handed to the team.

**How it differs from Claude Code, OpenCode or Deep Agents with skills.** A harness is one engineer: one session, one task, and a human next to it who starts it, watches and merges. It writes memory and `CLAUDE.md` to disk, but only within its session and machine. The factory is everything around the engineers. It does not replace the harness; it runs the harness inside a job:

| Need | Harness with skills | Factory |
|---|---|---|
| Write code for a task | Yes | Yes (through a harness) |
| Work while the owner sleeps, through a queue of many tasks | No | Queue, scheduler, budgets |
| Take tasks from chat, answer with cards, keep the tracker | No | Yes |
| Prevent a merge without checks and the owner's Approve | On trust | Gates in code |
| Remember decisions across tasks, roles and vendors | Partly, locally | Book + search |
| Isolation, secrets, production rollback | No | Yes |
| Learn from the owner's edits and from mistakes | No | findings → rules |

The right column is the design. The rows about the queue, chat, gates, isolation and rollback ran live. Memory across tasks is stored and shows no gain yet, and learning from edits and mistakes is not built (state per goal: `docs/vision.md`).

The risk of overengineering is real. So the plan goes in phases, and phases 0–3 are the minimal core that already pays off: Slack → PR with checks → the owner's button. Each next phase starts only when its absence hurts.

**What a user of the factory gets.** Nightshift is self-hosted: one `docker compose up` on the user's machine or VM, not a hosted service and not an app builder for new projects. It works on existing repositories. The user talks to it through Slack, a terminal or their own Claude client (section 15). They customize it with files in their own repository (instructions, skills, rules, checks, toolchain), changed through pull requests like any code (section 17), and with `tenant.yaml` in their instance. A read-only web UI shows what it does (section 15).

**Three required properties:**

1. **A standalone product.** Its own repository and versioned images. Nothing about specific projects in the factory code.
2. **A new project is connected by config** in any instance, with its own chat, tracker, repository, stack and governance profile, without changing factory code (section 17).
3. **The factory improves itself** from the owner's feedback, check results and audits, but cannot weaken its own gates without the owner's decision (section 10; the gates hold today, the improvement loop is not built).

## 2. Principles

1. **One database.** Postgres is the book, the queue and the search. No Kafka, Redis, Temporal or separate vector DB.
2. **Code writes the book, not an agent.** The runner records every agent turn before and after it runs.
3. **An agent only where judgment is needed.** Dispatcher, gates, merge, release, sync and watchdog are Go code.
4. **Code performs side effects.** An agent returns a result that matches a JSON Schema. Push, PR, merge, chat and tracker messages are done by the `nightshift` service. Neither the agent nor the worker holds GitHub, chat or tracker tokens.
5. **Cheap checks before expensive ones.** Deterministic tools first (seconds, $0), then LLM rubrics, then a strong model, then a human.
6. **Rules into tools; words last.** A mistake becomes a linter, an analyzer rule, a test or a schema; text in a skill or `LEARNINGS.md` only when nothing else works.
7. **Gates live in factory code.** A merge is impossible until checks pass and, if the policy requires, the right people approved. In the `solo` profile only `nightshift` merges, and a GitHub ruleset is an extra layer. In the `team` profile the team merges under the repository rules; the factory only hands over the PR.
8. **Irreversible actions only on a human's button.** Production deploys, production migrations, billing, data deletion, access and secrets. The gate is code without AI. The only exception is an SLA permission that the owner switches on in advance for blast radius `low` in the `solo` profile (section 7); `critical` never qualifies, and `team` has no SLA.
9. **Evidence, not words.** Only artifacts count: tool reports, video, screenshots, traces, before/after numbers.
10. **Heavy things go to files.** Logs, transcripts, SARIF reports and video live in the `artifacts` volume. A prompt gets a path and a short summary.
11. **Documents are for humans.** PRDs, ADRs and component designs are short, follow a template and include a mermaid diagram.
12. **A project's instructions are its own.** If a project already has `AGENTS.md`, skills and agent configs, the factory uses them as they are. For a project without instructions the factory creates `AGENTS.md`: an index of about 100 lines with links to standards, `docs/`, skills, a glossary and `LEARNINGS.md`.
13. **A project describes itself.** Project commands come only from `.nightshift/project.yaml`, and always from the `main` version, never from the PR branch.
14. **No vendor lock-in.** Vendor products (Claude Tag, Claude Code Projects, cloud agents) are an option, not the foundation.
15. **Languages.** Factory code: Go for the core, Python for evals and data, TypeScript only for the factory's frontend and e2e; no Java in factory code, Rust only when clearly needed and with an ADR. Projects can use any stack: the project's own toolchain and `verify` run every language, and stack packs add their quality tools.
16. **The working language is English.** PRDs, ADRs, standards, skills, code, comments, PRs, commits, tracker issues and cards are in English. The owner may write to Lead in Russian: Lead answers in the thread in Russian, but everything that goes to git, the tracker and cards stays in English. Doc-lint checks this.
17. **An instance is a trust boundary.** Personal and corporate code, their providers, secrets, book, artifacts and logs never share an instance.

## 4. Components

| Component | Purpose | Input → output | Where it lives | Language |
|---|---|---|---|---|
| **nightshift** | Core: tenants, chat and tracker adapters, projections, dispatcher and fair scheduling, jobs API for workers, provider router, repository mirrors and push, gates, merge train, release, outbox, indexer, watchdog | Chat events, tracker and GitHub polling, job results → book, jobs, cards, merges (in `solo`) | `nightshift` container | Go |
| **Book** | Source of truth and queue | `tasks`, `events`, `jobs`, `outbox`, `reviews`, `findings`, `standards_index`, `documents`, `budgets`, `settings`, `eval_runs` | `postgres` container | SQL |
| **runner** | Takes a job through the jobs API, prepares a worktree from the repository mirror (`repos` volume, read-only), selects standards and skills, runs the role and checks as the agent user, returns the result and the patch | Job + role → result by schema, patch, reports with sha256, usage | `worker` container, an OS user separate from the agent | Go |
| **Harness adapters** | One interface to agents and models (`claude`, `copilot`, `codex`, `api`, `fake`, later `opencode`, `acpx`) | `Run(RunRequest)` → `RunResult`: result by schema, session, transcript path, usage, exit reason (section 21) | Inside the runner; nightly batch calls of eval judges are sent by `nightshift` | Go |
| **ns CLI** | Read-only agent tools: search, standards, task. Access is limited by role | Query + job token → JSON with links | worker image, talks to `nightshift` | Go |
| **nightshift check** | The project's `verify` plus factory checks (gitleaks, osv-scanner, opengrep, doc-lint); converts reports to SARIF and turns new violations into findings | Worktree + standards + `main` baseline → SARIF, findings | Inside the runner, runs as the agent user | Go |
| **doc-lint** | Document structure: template, sections, length limits, diagram, front matter | Markdown → violations | Subcommand of `nightshift check` | Go |
| **Review policy** | Computes blast radius, decides whether a human is needed; review queue, reminders | Task, diff, tags, rules, switch → level, review request, `reviews` | Inside `nightshift` | Go |
| **Control panel** | Slack app Home tab: work in progress, review queue, switches, limits, task context | Book, `settings` → Block Kit view; clicks → events and setting changes | Inside `nightshift` | Go |
| **learn and audit** | Self-improvement loop and periodic audit (section 10) | findings, reports → PRs with standards, skills, rules | Periodic River jobs | Go + agent roles |
| **Polygon and evals** | Regression runs of the factory on reference tasks | Task set → quality, cost and time metrics | `evals/tasks/` of this repository, run locally (ADR 0011) | Python |
| **Transcription** | Slack voice messages → text | Audio → text in the thread and the book | Job in the worker, faster-whisper on CPU | Python |
| **Integration adapters** | Tracker (Linear; later Jira), documents (git; later Confluence), chat (our own Slack app; at work a corporate Slack or GitHub only), external checks (CodeQL, Sonar as findings), logs (later Splunk, read-only) | Core commands → API calls; external events → book events | Inside `nightshift`, `internal/adapters/` | Go |
| **Stack packs** | Quality tools, configs and worker image for the project's stack | `project.yaml: stack` → tools, configs, image | `nightshift/stacks/<pack>/` | Dockerfile, YAML |
| **Tenant pack** | Everything the factory knows about a project | Files → loaded at startup | `tenants/<name>/` + `.nightshift/` in the repository | YAML, Markdown |

## 18. Things to keep in mind

Security is section 16, observability 15, retention 14.

### Irreversible actions

Production deploys and migrations, billing, deleting data and tenants, access and secret changes, messages to real people, DNS: all blast radius `critical`, so SLA auto-merge and `off` never apply. Migrations are expand-only and checked by squawk; a production migration runs in `release` after the button, with a backup first, so a code rollback needs no schema rollback.

### Limits and cost of the personal instance (checked 2026-11-22)

| Service | Limit that matters |
|---|---|
| Claude Ultra, $200 per month | 10× Pro weekly, a separate weekly limit for Fable; shared with the owner's own chats and `claude -p` |
| Ultra API credits, $200 per month | After 7 days on the plan; one Console organization; API, Agent SDK and `claude -p` with a key, not the GitHub Action or IDEs; no rollover; stop without charges unless auto-reload is on |
| LangSmith Developer | $0, 5,000 traces per month, 14-day retention |
| Linear Free | 250 issues, 2 teams; agent subtasks live in the book |
| Slack Free | 90 days of visible history, 10 apps; Socket Mode and the Home tab unlimited |
| GitHub Free | Private Actions ~2,000 Linux minutes per month (a self-hosted runner is free); rulesets on private repositories need a paid plan; 500 MB for packages and artifacts |

### Subscription terms in automation

- The Claude subscription runs only through an unmodified `claude` on the account of the person who runs the instance, one session at a time, as ordinary individual use; bulk work uses API credits (section 12). If the use is judged not ordinary, that person's own chats are limited too: hence `concurrency: 1` and a soft `weekly_share`.
- Company code never runs on a personal subscription or credits: a `trust_domain: work` instance refuses `auth: subscription` and `auth: chatgpt` when it loads.
- Other people's Claude credentials are never stored or used; a product for others means their own instance or their API keys under commercial terms.
- Codex: CI uses `CODEX_API_KEY`, never the ChatGPT plan. `codex-sub` follows the Claude subscription rules and keeps its token like a password. The Codex [auth](https://learn.chatgpt.com/docs/auth) page advises an API key for automation (**unverified**, paraphrase read 2026-11-26); if the terms forbid this use, roles move to `codex-api`, one line of `providers.yaml`.
- `nightshift doctor` reminds the operator weekly to recheck the terms.

### Reliability

- An expired worker lease requeues the job while attempts remain, then records `lease_expired`; outbox recovery is in section 3.
- External effects go through the outbox with idempotency keys; the tracker is reconciled with the book.
- The merge train journals every step and reconciles with GitHub after a restart (section 7).
- A harness failure retries on the next provider; a limit parks the work until the reset. 401 and 403 are not retried: the work parks and a "Blocker" arrives; `nightshift doctor` warns before tokens expire.
- A production rollback is a revert PR plus `rollback`, automatic when smoke fails. A factory rollback is `scripts/stable.sh up <previous tag>`.

## 19. What we take from each source

Each outside system we learned from, what we take and what we do not, is in `docs/prior-art.md`.

## 24. Where concrete projects are described

Not here. Each tenant is described in its own pack: `.nightshift/` and the project documents in its repository, `tenants/<name>/` in its instance. The core and this document do not know about them; `nightshift tenant list` shows an instance's tenants. If a tenant is missing a core capability, that is a task for a new pack or a schema field in `nightshift`, not a core change for the project.
