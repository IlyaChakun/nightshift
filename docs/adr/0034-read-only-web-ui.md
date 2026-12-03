---
status: accepted
date: 2026-12-03
---

# A read-only web UI over a JSON read API

## Context and Problem Statement

The owner wants to see in a browser what the factory does: tenants, tasks, agents and their prompts, memory, spend (2026-12-03). The MCP door reads tasks and memory one tenant at a time as chat text, and nothing reads roles or prompts. ADR 0006 deferred a web UI; the owner now asked for an API-first React app, standalone from the Go binary.

## Considered Options

- Keep the MCP door and Grafana as the only views
- Go server-side HTML with htmx inside `nightshift`
- A JSON read API in `nightshift` and a standalone React app in its own container (chosen)

## Decision Outcome

Chosen option: "a JSON read API and a standalone React app", because the owner asked for it and Go functions (`summary`, `doors`) already read the data, so the API is thin wrappers and the app holds no business logic.

- **Read only, held in four layers.** Approve, cancel, reply and settings stay in Slack, the terminal and the MCP door, so a decision has one path and one set of checks. A card waiting for the owner is shown with a link to where it is answered, never a button.

| Layer | Holds it by |
|---|---|
| Proxy | the `ui` container forwards `GET` and `HEAD` only |
| API | `GET` routes only, 405 for any other method; `readapi` may not import a decision, outbox or code host package (`archtest`) |
| Book | a Postgres role with `SELECT` only on the tables the routes read; web reads are not written as book events |
| App | a Playwright check that every request a screen makes is a `GET` and that no screen has a form |

- **Same read models as the doors.** Timelines are masked, search and memory go through the one reader as reader `door`, and nothing returns a transcript, a token, a secret or a raw row. Prompts are the role files in the image.
- **What matters, not every field** (owner, 2026-12-03). Each screen answers one question, its heading. Lists show title, state, age and cost; long text opens on a click. Events use the timeline's plain words; no payload JSON, ids, hashes or leases.
- **The contract lives in code, not in a document.** `schemas/readapi.yaml` (OpenAPI 3.1) is the only list of routes and fields, and `ui/` the only list of screens; no design text repeats them. Five checks in CI keep the two sides true:

| Check | Fails when |
|---|---|
| Routes | the router and the contract's paths differ, either way |
| Responses | a handler returns a field or type the contract does not describe |
| Fixtures | the Go tests' JSON differs from the app's fixtures |
| Types | the app's types differ from the generated ones |
| Screens | a screen fails its type check or its Playwright test on the fixtures; each test asserts the screen's question and that no id or JSON is shown |

- **First screens**, at the time of this decision: Overview (what needs me, what runs now and since when, the instance's version and health), Tasks, Task (what happened and why), Activity (the event log in plain words, paged), Spend (where tokens and money go), Memory (each tenant's facts and search, and the factory's lessons), Agents (roles, models, limits, skill names, prompts), Tenants. A screen test also checks that every contract route is used by a screen, so nothing the API offers is left unseen. Later screens come with their test, without a design change.
- **Local only.** The API binds on an internal compose network and needs a bearer token of at least 32 characters, which the `ui` container's proxy adds; the app is published on `127.0.0.1` only. No egress host, account or login page; remote access is out of scope.
- **Opt in.** The `ui` compose profile starts the app; the base stack does not change.
- **Libraries: generated, not written.** Checked on the npm registry on 2026-12-03, all MIT unless named.

| Need | Library | Why |
|---|---|---|
| Build, language | Vite 8, React 19, TypeScript strict | the default |
| API types and calls | `openapi-typescript` 7, `openapi-fetch`, `openapi-react-query` | generated from the contract |
| Data loading | TanStack Query 5 | caching, polling, loading and error states |
| Routing | TanStack Router 1 | filters and pages in typed URLs |
| Components | Radix Themes 3 | accessible parts and dark mode, no own CSS |
| Text | `react-markdown` 10 | prompts and specs are Markdown; raw HTML off |
| Lint and format | Biome 2 (MIT or Apache-2.0) | one tool for both |
| Tests | Playwright 1 (Apache-2.0), `@axe-core/playwright` 4 (MPL-2.0, test only) | screens and accessibility |

Not taken: a hand-written client, shadcn/ui (copied code), Tailwind, Redux, charts.

### Consequences

- Good: every tenant, task, role and prompt on the Mac, with no model tokens spent; the app can be dropped without touching the core.
- Bad: TypeScript, Node and a frontend build join the factory's CI and supply chain (lockfile, pinned image).
- Bad: a new read surface to keep masked.
- Bad: plan, status and live checks live in the repository, so the app links to them; skill texts live in the worker image, so Agents shows names only.
- Bad: Activity needs an index on `events (tenant, id)`.

## Pros and Cons of the Options

### Keep the MCP door and Grafana

- Good: nothing to build; Grafana shows book views in the `obs` profile.
- Bad: no roles, prompts or tenant view; one tenant per connector; reading costs tokens.

### Go server-side HTML with htmx

- Good: one binary, no Node in CI.
- Bad: not what the owner asked for; HTML handlers mix view and data.
