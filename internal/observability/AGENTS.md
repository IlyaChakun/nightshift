# internal/observability/

Observability plane (ADR 0026, design file `docs/design/11-observability.md`): what the factory measures about itself and reports, from the book and read-only repository health.

| Package | Owns |
|---|---|
| `summary` | the morning summary, the digest, `/ns status`, repository health and one task's timeline |
| `journey` | whether a task moved as its owner expects: pull request in time, never idle, no loop, every message answered |

## Rules

- It reads state and decides nothing: no task moves, merges or messages start here; the caller sends what it builds.
- May import observability, data, customization and only `flow` from control; the digest's sources (`MergeLog`, `PlanLog`, `RepoHealth`) are its own interfaces; `internal/testing/archtest` enforces it.
- A new book metric is a query in `internal/data/book/queries/` plus its wording here; its numbers stay in SQL.
