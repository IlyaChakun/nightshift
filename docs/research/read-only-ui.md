# Read-only web UI: detailed design

The owner sees in a browser what the factory does: tenants, tasks, agents, prompts, memory and spend. The app only reads. Each screen answers one question in plain words. The decision is ADR 0034, the summary is design section 15 ("Read-only web UI"), and the items are `docs/plan/ui/README.md`. This note holds what those leave out: the questions behind each screen, the API, security, tests, cost and risks. Owner's request of 2026-12-03; the UI should show what matters, not every row or field.

## What the owner gets

| Today | With the app |
|---|---|
| Ask the coordinator or call MCP tools per tenant; answers come as chat text | One page per question, every tenant at once, no model tokens spent |
| Roles and prompts read in the repository at some commit | The prompt the running image uses |
| Spend and Lead quality in the morning digest once a day | The same numbers whenever the page is open |

It does not replace Slack or the MCP door: every decision (Approve, Edit, Cancel, Merge) stays there.

## Principle: show what matters

- **One question per screen.** The screen's heading is the question it answers. A number with no decision behind it is left out.
- **Plain lines, not rows.** An event is shown as the timeline already words it ("Builder opened pull request #37"), never as its JSON payload. Ids, trace ids, hashes, leases, worker ids and raw `jsonb` are not shown.
- **Summary first, detail on demand.** Lists show title, state, age and cost; the spec text, a whole message or a prompt opens on a click.
- **Nothing a person cannot act on or learn from.** Internal tables (River queue, artifacts, harness sessions) stay in Grafana and `psql`.

## Screens

| Screen | The question it answers | What it shows |
|---|---|---|
| Overview | What needs me, and is the factory healthy? | Per tenant: cards waiting for the owner, open tasks by state, the last 24 hours (tasks done, cost, limit hits), CI health signals, Lead's correction rate |
| Tasks | What is the factory working on, and what did it finish? | Open and recent tasks of all tenants: title, tenant, state, age, pull request link, cost; filter by tenant and state |
| Task | What happened in this task and why? | The masked timeline in plain lines: moves, each agent run with time, tokens and cost, why a run stopped; the spec and Lead's replies on a click |
| Activity | What did the factory do lately, across tasks? | The event log as plain lines, newest first, 50 per page; filter by tenant, task and kind group (decisions, agent runs, gates, messages) |
| Spend | Where do tokens and money go? | Cost and tokens by role, model and tenant over 1, 7 or 30 days; limit hits; the most expensive tasks |
| Memory | What does the factory remember about a project? | Memory facts with source and expiry; search over earlier work, as the MCP door shows it |
| Agents | Who works here and with which instructions? | Each role: harness, model, effort, limits, skills, tenant overrides, and the prompt text |
| Tenants | Which projects are connected and how? | Repositories, chat and tracker adapter, doors on, review policy, budget; never a secret or its path |

```mermaid
flowchart LR
  browser["Browser on the Mac"] -->|"127.0.0.1:3100"| ui["ui container: static app + proxy"]
  ui -->|"/api/ + bearer token, internal network"| api["nightshift: read API, GET only"]
  api --> fns["summary, doors, config, roles"]
  fns --> book[("Book")]
```

## API

`/api/v1`, JSON, `GET` only. The contract is `schemas/readapi.yaml` (OpenAPI 3.1), and it is the only description of routes and fields: this note does not list them, so it cannot drift. Each route wraps a function that already reads (`summary`, `doors`, `config`, the role files); Activity and Spend add two read queries. An unknown tenant gets 404, like a missing task. Lists are bounded (50 tasks, 50 events a page, 10 search hits).

### How the contract stays true

| Check | Fails when |
|---|---|
| Routes match the contract | the router has a route the file lacks, or the file names one the router lacks |
| Responses match the contract | a handler returns a field, type or required value the file does not describe |
| Fixtures are current | the JSON the Go tests produce differs from `ui/e2e/fixtures/` |
| Types are current | `ui/src/api.gen.ts` differs from what `openapi-typescript` generates from the file |
| Screens use the contract | the app's type check or a Playwright test on the fixtures fails |

All five run in `make verify` and CI, so a change on one side without the other is red in its own PR.

## Security

- **No write path.** The router registers `GET` only; a test sends every other method to every route and expects 405. Nothing in `readapi` imports a decision function, `outbox`, `codehost` or a write query (an `archtest` rule).
- **Same masking as the doors.** Timeline, activity, memory and search pass the existing masker; a test plants a token-shaped string and checks no response carries it.
- **Token and network.** The API is on only when the `ui_token` secret exists, binds on an internal `ui` network that only `nightshift` and `ui` share, and checks the token in constant time, like the remote door. The worker is not on that network (T6 test).
- **Local only.** The `ui` container publishes `127.0.0.1:3100`. No login page; reaching it from another machine needs a tunnel or VPN the owner chooses, which is out of scope.
- **Prompts are not secrets** (they are in the public repository); tenant config shows names, never secret values or file paths.

## App

- Vite, React and TypeScript in `ui/`; React Router for the eight screens; plain `fetch` with types generated by `openapi-typescript` from the contract. No state library, no component kit beyond plain CSS with light and dark themes.
- Polls the open screen every 30 seconds (chosen, not measured); no websocket.
- Times in the browser's time zone; costs in USD with two decimals.

## Tests

| Level | What |
|---|---|
| T1 | each handler on a fake backend; 405 and 401; the contract check of every response |
| T3 | tasks, timeline, activity paging without gaps or repeats, spend totals equal `counters`, masking, on Postgres |
| T6 | the API is unreachable from the worker network and without the token |
| App | `tsc`, lint, one Playwright test per screen on fixtures that the Go tests write from real responses, an axe check, a phone-width run |
| Live | on the Mac: the stream's Done criterion |

The fixtures tie both sides to one contract: a Go change that breaks a screen fails the app's tests in the same PR.

## Cost

An estimate, not measured: six pull requests under ~400 lines each, built on the default model by one thread; the CI `ui` job adds a Node install, build and Playwright run, only on changes under `ui/` or to the contract. No model tokens at run time.

## Risks

- **Attention.** The app competes with live checks and market-brain steps. Mitigation: one build thread, items in order, nothing after W6 until the owner has used it.
- **Masking gaps.** A new event kind could carry text the masker misses. Mitigation: Activity shows the timeline wording only, so a new kind shows its kind name until it has a wording.
- **Drift.** A screen that nobody reads still costs CI time. Mitigation: the Later list grows only on the owner's request after using the app.
- **Supply chain.** npm packages join the repository. Mitigation: lockfile, pinned Node, a pinned server image, Dependabot as for Go.

## Not in scope

Any write action; remote access; the MCP gateway (not built); plan, status and live checks (they live in the repository: the app links to them); findings, outbox, settings and table sizes (Later in the plan).
