---
status: accepted
date: 2026-12-03
---

# A read-only web UI over a JSON read API

## Context and Problem Statement

The owner wants to see what the factory does without asking a chat: tenants, tasks and their timelines, agents and their prompts, factory memory, CI health and Lead's numbers, in a browser (2026-12-03). The MCP door already reads most of this, one tenant at a time and as chat text; it has no list of tenants, roles, prompts, CI health or Lead numbers. ADR 0006 deferred a web UI until a second person or the cloud, and design section 15 named Go with server-side HTML and htmx for it. The owner asked for an API-first React app, standalone from the Go binary.

## Considered Options

- Keep the MCP door and Grafana as the only views
- Go server-side HTML with htmx inside `nightshift`
- A JSON read API in `nightshift` and a standalone React app in its own container (chosen)

## Decision Outcome

Chosen option: "a JSON read API and a standalone React app", because the owner asked for it, and the data is already read by Go functions (`summary`, `doors`), so the API is thin wrappers and the app holds no business logic.

- **Read only.** The API answers `GET` and nothing else; every other method gets 405. Approve, cancel, reply and settings stay in Slack, the terminal and the MCP door, so a decision has one path and one set of checks.
- **Same read models as the doors.** Timelines are masked, search and memory go through the one reader as reader `door`, and nothing returns a transcript, a token, a secret or a raw row. Prompts are the role files in the image.
- **Contract first.** One OpenAPI file in `schemas/` describes every response. Go tests validate each response against it and write the fixtures that the app's Playwright tests load; the app's types are generated from the file.
- **Local only.** The `nightshift` API binds only on an internal compose network and requires a bearer token of at least 32 characters. The `ui` container serves the built app, proxies `/api/` with the token, and publishes `127.0.0.1` only. No new egress host, no account, no login page. Reaching it from outside the machine is not in scope.
- **Opt in.** The `ui` compose profile starts the app; the base stack does not change.

### Consequences

- Good: the owner sees every tenant, task, role and prompt on one screen, on the Mac, without spending model tokens.
- Good: the app can be thrown away without touching the core; the read API stays useful for other clients.
- Bad: TypeScript, Node and a frontend build join the factory's CI and supply chain (lockfile, pinned image).
- Bad: a new read surface to keep masked; a schema change that breaks the contract fails both sides' tests.
- Bad: plan, status and live checks live in the repository, not the book, so the app links to them instead of showing them.

## Pros and Cons of the Options

### Keep the MCP door and Grafana

- Good: nothing to build; Grafana already shows book views in the `obs` profile.
- Bad: no roles, prompts or tenant view; one tenant per connector; chat text costs tokens to read.

### Go server-side HTML with htmx

- Good: one binary, no Node in CI.
- Bad: the owner asked for an API-first React app; HTML handlers mix view and data, so no other client reuses them.
