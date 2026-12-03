---
status: accepted
date: 2026-12-03
---

# Technical decisions of the read-only web UI

## Context and Problem Statement

ADR 0034 decided what the read-only web UI shows and that it only reads. This record holds how it is built, so the build thread and later changes do not re-decide it: the API shape, the contract and what keeps it true, the libraries, serving, the read-only layers and the tests. The aim is the least own code that still has typed, tested, maintainable edges.

## Considered Options

- OpenAPI 3.1 contract, Go handlers on the standard library, a generated TypeScript client (chosen)
- Protocol Buffers with Connect, as market-brain uses
- Hand-written JSON handlers and a hand-written `fetch` client, no contract file

## Decision Outcome

Chosen option: "OpenAPI 3.1 and a generated client", because every factory contract is already JSON Schema in `schemas/` with its validator (`santhosh-tekuri/jsonschema` in `go.mod`), OpenAPI 3.1 schemas are JSON Schema, and the TypeScript side is generated, so neither side is written twice.

| Topic | Decision | Not taken |
|---|---|---|
| API shape | REST over JSON under `/api/v1`, Go `net/http` `ServeMux` patterns, one package `internal/experience/readapi` | a web framework, GraphQL |
| Errors | `application/problem+json` (RFC 9457) with a stable `type` per error | ad hoc error bodies |
| Time and money | RFC 3339 in UTC, shown in the browser's zone; cost as a USD number | local times in the API |
| Paging | keyset: `before=<id>`, 50 a page, a `next` link in the reply | offset paging, which repeats or skips rows while events arrive |
| Freshness | the open screen polls every 30 seconds (chosen, not measured) and stops while the tab is hidden | server-sent events or websockets, a long-lived connection through the proxy |
| Auth | a bearer token of at least 32 characters, checked in constant time as the remote door does; the proxy adds it, so the browser never holds it | a login page, cookies |
| Database | the API's pool connects as a role with `SELECT` only on the tables it reads; reads are not written as events | the `nightshift` role |
| Serving | a pinned unprivileged nginx image serves the built files and proxies `/api/`; Content Security Policy `default-src 'self'`; no CDN or web font | Node at run time, serving from the Go binary |
| Build | Node 26 (current LTS on 2026-12-03, [nodejs.org/dist/index.json](https://nodejs.org/dist/index.json)) pinned in `mise.toml` and the image stage by digest; `npm ci` from the lockfile; Dependabot for npm | floating tags |
| Code layout | one file per screen under `ui/src/routes/`, generated code in `ui/src/api.gen.ts` only, no global store | shared state across screens |

**Libraries.** Checked on the npm registry on 2026-12-03; MIT unless named.

| Need | Library |
|---|---|
| Build and language | Vite 8, React 19, TypeScript strict |
| API types and calls | `openapi-typescript` 7, `openapi-fetch`, `openapi-react-query` |
| Loading, cache, polling | TanStack Query 5 |
| Routing, filters in the URL | TanStack Router 1 |
| Components and dark mode | Radix Themes 3 |
| Markdown (prompts, specs), raw HTML off | `react-markdown` 10 |
| Lint and format | Biome 2 (MIT or Apache-2.0) |
| Screen and accessibility tests | Playwright 1 (Apache-2.0), `@axe-core/playwright` 4 (MPL-2.0, tests only) |

Not taken: shadcn/ui (copies component code into the repository), Tailwind, Redux, a chart library in the first screens.

**Read only, in four layers.**

| Layer | Holds it by |
|---|---|
| Proxy | forwards `GET` and `HEAD` only |
| API | `GET` routes only, 405 for any other method; `archtest` keeps decision, outbox and code host packages out of `readapi` |
| Book | the `SELECT`-only role |
| App | a Playwright check that every request is a `GET` and no screen has a form |

**The contract stays true.** All run in CI on every change to `schemas/readapi.yaml`, `internal/experience/readapi` or `ui/`.

| Check | Fails when |
|---|---|
| Routes | the router and the contract's paths differ, either way |
| Responses | a handler returns a field or type the contract does not describe |
| Fixtures | the Go tests' JSON differs from the app's checked-in fixtures |
| Types | `ui/src/api.gen.ts` differs from what the generator makes |
| Screens | a screen fails its type check or its Playwright test on the fixtures; each asserts the screen's question, that no id or JSON is shown, and that every route is used by some screen |

### Consequences

- Good: the only hand-written TypeScript is screens; the client, types and cache are generated or library code.
- Good: a change on one side without the other fails in its own pull request.
- Bad: two generators (Go fixtures, TypeScript types) to keep pinned.
- Bad: Activity needs an index on `events (tenant, id)` and a migration for the read role.

## Pros and Cons of the Options

### Protocol Buffers with Connect

- Good: one schema for Go and TypeScript, streaming built in.
- Bad: a second contract language beside JSON Schema and new tools (`buf`); streaming is not needed for a read view.

### Hand-written handlers and client

- Good: no generator.
- Bad: types written twice and drift found only at run time.
