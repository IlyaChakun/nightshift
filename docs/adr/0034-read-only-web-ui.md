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

- **Read only.** Every screen but Chat reads only; settings stay in Slack, the terminal and the MCP door. The Chat screen writes through a door of its own with the doors' checks ([ADR 0039](0039-web-chat-door.md)). Outside Chat, a card waiting for the owner is shown with a link to where it is answered, never a button. How the code holds this, in four layers: ADR 0035.
- **Same read models as the doors.** Timelines are masked, search and memory go through the one reader as reader `door`, and nothing returns a transcript, a token, a secret or a raw row. Prompts are the role files in the image.
- **What matters, not every field** (owner, 2026-12-03). Each screen answers one question, its heading. Lists show title, state, age and cost; long text opens on a click. Events use the timeline's plain words; no payload JSON, ids, hashes or leases.
- **The contract lives in code, not in a document.** `schemas/readapi.yaml` is the only list of routes and fields, and `ui/` the only list of screens; no design text repeats them. The checks that keep them true: ADR 0035.
- **Screens**, chosen by the owner on a clickable mockup on 2026-12-03, all in the first build: Overview, Tasks, Task (its path drawn on the flow's state graph, the timeline, technical decisions, memory used), Activity, Decisions (merges with reason and revert link, the digest), Spend (per day, role, model, tenant and task, and spend on tasks that never shipped), Health (only what the factory records; the page calls no outside service), Memory (facts, task outcomes, agent notes, lessons), Rules (standards per language and how often each caught something), Agents (with the whole flow), Tools (the door's tools per tenant, what each role reaches), Tenants. A screen test also checks that every contract route is used by a screen. Later screens come with their test, without a design change.
- **Local only.** The app is published on `127.0.0.1` only; no egress host, account or login page; remote access is out of scope.
- **Opt in.** The `ui` compose profile starts the app; the base stack does not change.

The technical decisions (API, contract, libraries, serving, security layers, tests) are ADR 0035.

### Consequences

- Good: every tenant, task, role and prompt on the Mac, with no model tokens spent; the app can be dropped without touching the core.
- Bad: TypeScript, Node and a frontend build join the factory's CI and supply chain.
- Bad: a new read surface to keep masked.
- Bad: plan, status and live checks live in the repository, so the app links to them; skill texts live in the worker image, so Agents shows names only.

## Pros and Cons of the Options

### Keep the MCP door and Grafana

- Good: nothing to build; Grafana shows book views in the `obs` profile.
- Bad: no roles, prompts or tenant view; one tenant per connector; reading costs tokens.

### Go server-side HTML with htmx

- Good: one binary, no Node in CI.
- Bad: not what the owner asked for; HTML handlers mix view and data.
