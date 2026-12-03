# K10. Technical decisions are recorded at every level

State: open

Source: the owner, 2026-12-03, in the project chat: the factory records business context, but technical decisions at different levels are often lost. Study of 2026-12-03 below.

## What gets lost today

| Level | Example | Record today | Gap |
|---|---|---|---|
| Stack: a new library | connect-go, protobuf-es (market-brain task 1043) | ADR; `dependency.no-research-record` blocks a manifest dependency no ADR names | none for `go.mod` and `package.json` |
| Stack: a new service or image | flagd, Prometheus, Grafana, Ollama in compose (tasks 1042, 1051, 1052) | only what Lead chooses to write (whether these got an ADR is not checked yet) | no check: an image is not a manifest dependency |
| Contract and data model | proto services, migration `00003` with analytics events (task 1053) | the spec's criteria, if any | no rule asks why this shape |
| Local choice | "no money library: `math/big`, round half away from zero", "Connect under `/api/` via StripPrefix so `nginx.conf` stays", "`src/gen` ignored by prettier and eslint" (task 1043) | Builder's and Lead's `handoff.decisions` in the book only | the tenant repository, its pull request and a later reader without the book never see it |

In task 1043 Lead's first spec planned the contract ADR but left writing it to Builder, where the dependency check would have sent the patch back; the owner fixed it with Edit. The factory's own repository records most choices in the design or an ADR (11 of 16 recent merged PRs that touched migrations, schemas, `deploy/` or the design named an ADR or a design section; two of the other five changed the design itself); its local choices live only in PR text.

## Verdict

Do it, as three small steps with no new document kind. Cost: one small code PR (K10a), a role text change (K10b), one gate extension (K10c). Strongest counter-argument: more records are more text that nobody reads, and Lead already spends extra rounds on its length rules. Answer: K10a reuses text Builder already writes, so it adds no agent work; only K10c blocks anything, and only on a new image.

## Items

- **K10a. `feat(pr): technical decisions in the pull request`.** Code adds a section `Technical decisions` to the body of a task's pull request from Builder's `handoff.decisions` (at most 10 lines, each cut at 200 characters; none means no section). The PR is in the tenant's history and searchable. T4: a Builder result with decisions opens a PR whose body lists them; one without has no section.
- **K10b. Role rule, Lead and Builder.** Lead: a spec that adds a service, an image, an API contract or a table names its ADR in `adr_paths` or carries the choice and its reason in the PRD; Lead writes that ADR itself (as for build-vs-buy). Builder: every choice that a later change must respect goes into `handoff.decisions` as "X, because Y". Check: a Lead eval case from task 1043's first spec (`evals/`, N21 format).
- **K10c. `feat(checks): a new compose image needs a record`** (proposed, not open). The dependency check also reads compose files: an `image:` that `main` does not have and no ADR names under "Considered Options" is the same finding as a new library. Starts only after K10a and K10b, if a tenant run adds an image without a record.

For the factory's own repository: the `finish-task` skill asks for a "Technical decisions" line in the PR description (this PR).

## How to check

Live: one market-brain step after K10a and K10b; its PR body lists Builder's decisions, and its spec names an ADR or PRD reason for every new service, contract or table. Record it in `docs/live-checks/`.
