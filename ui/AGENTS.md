# ui/

The web UI (ADR 0034, 0035, 0039): React, TypeScript strict, Vite, over the GET-only API `internal/experience/readapi`. Only the Chat screen writes: through `src/door.ts`, `POST` under `/door/` to the chat door `internal/experience/webdoor`, which has no sign-in (local only). No other screen has a form or a button that writes.

- `schemas/readapi.yaml` is the only list of routes and fields. `src/api.gen.ts` is generated from it (`npm run gen` in `ui/`); `npm run gen:check` fails when it is stale. TypeScript stays on 5.x because `openapi-typescript` 7 needs its compiler API.
- One file per screen under `src/routes/`, no global store, no ids, hashes or payload JSON on screen, except the short revision of a deployment on the environments screen, which is what that screen is about (design section 17). Flow states, groups and moves come from the flow route; the app lists none.
- Tests are Playwright on `e2e/fixtures/*.json`, which the Go tests of `readapi` write (`go test ./internal/experience/readapi -update`); never edit a fixture by hand. Every screen gets a test that asserts its question, an axe check, a phone-width run and the GET-only check (`e2e/fixtures.ts`); the Chat screen's tests answer `/door/` themselves (`e2e/chat.spec.ts`).
- `make ui-verify` runs lint (Biome), the type check, the generated-client check and the tests. CI runs it as job `ui` when `ui/`, the contract or the Node pin changes. Node is pinned in `mise.toml`; install with `npm ci`, never `npm install`, except to change a dependency.
- No CDN, web font or outside request: the proxy image sets Content Security Policy `default-src 'self'`.
