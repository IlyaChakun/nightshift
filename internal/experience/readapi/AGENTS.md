# internal/experience/readapi

The JSON read API of the web UI (ADR 0034, 0035; plan `docs/plan/ui/`). Read only, masked, no decisions.

- The contract is `schemas/readapi.yaml`; change it in the same PR as the handler. `Routes()` lists the routes; `TestRoutesMatchContract` compares it with the file's paths, and every response is validated against it.
- Fixtures for the app are `ui/e2e/fixtures/*.json`, written by `go test ./internal/experience/readapi -update`; a stale file fails the test.
- `GET` routes only; any other method is 405. `archtest` (`TestReadAPIReachesNoWritePackage`) keeps decision, outbox, code host and adapter packages out, directly or transitively.
- `Book` reads through the pool of the `readapi_ro` role: `SELECT` only, granted per table in a migration. A new screen that reads a table adds its grant (migrations 00023 and later).
- Text that leaves the host goes through `Mask`; the timeline's actor is a role, `system` or `owner`, never a person's id.
- The flow graph comes from `flow.Edges`, never a list here.
- No handler calls an outside service, and reads are not written as events.
- Overview, health, memory and search read through `memory.Store` and `search.Index` as reader `door` (full text, no embedder, so no outside call); a signal the book does not hold is `recorded: false`, never probed.
- Activity pages by `before=<last id>`, never offset; its kind groups are `groups()`. Worded and masked by `summary.BuildMaskedTimeline`, one event at a time.
- Spend is instance-wide (`/spend`, `?tenant=` limits it to one), limited to the tenants of the instance; a subscription provider's cost is an API-price estimate, flagged `subscription`; its totals must equal `summary.Count` (tested).
- Rules read the cards through `standards.List` (the one `experience → assurance` port); tool names come from `mcpdoor/toolset`, never from `mcpdoor`, which imports the deciding packages.
