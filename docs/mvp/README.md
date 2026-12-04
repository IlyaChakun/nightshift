# The Nightshift MVP

> The MVP is phases 0 to 6 of design section 22: a task from chat becomes a spec, code, checks, a preview with evidence and a release, behind gates, on one `docker compose up`. It closed on 2026-12-04. The live validation on the owner's Mac passed on 2026-11-29, and market-brain, the first real tenant, has released product code through the factory since 2026-12-02. Open items, mostly live checks of built work, are in [`docs/plan/mvp-followups/README.md`](../plan/mvp-followups/README.md). Next: the factory develops itself (`docs/plan.md`).

## What was built

| Phase | What it gave | Record |
|---|---|---|
| 0–2 Skeleton, book, runner | `make verify`, schemas, the harness interface; the book on Postgres with River; the worker container, one job each, egress allowlists, no tokens in the worker | design section 22; `make drill` |
| 3 Builder, checks, gates | roles from YAML, `nightshift check`, protected paths, the merge train, the human-review status, cards, the digest, twins; the factory as its own tenant | [phase-3](phase-3/README.md) |
| 4 Standards and documents | stack packs, doc-lint, `standards sync`, L4 rubrics, the polygon and `nightshift eval` | [phase-4](phase-4/README.md) |
| 5 Lead | spec, questions and tasks from a raw idea; task dependencies; project memory; search and duplicates; the tracker projection; the supervisor and model pins | [phase-5](phase-5/README.md) |
| 6 Verifier, preview, production | the `Deployer` and `compose-local`; Verifier acceptance in a browser; the evidence card; release, automatic rollback and the revert pull request; `deploy/upgrade.sh` | [phase-6](phase-6/README.md) |
| Validation | claims E1 to E7 proved live on the Mac, stages V0 to V6 | [validation](validation/README.md) |

Cross-phase streams that served the MVP keep their folders in `docs/plan/` (architecture, go-quality, journeys, knowledge, ui, upgrades): `docs/plan.md` lists them.

## What was checked live

| Claim | Result | Evidence |
|---|---|---|
| E1 The stack upgrades, restores and isolates | passed 2026-11-28 (V1); `make drill` 22 of 22 on 2026-11-25 | [validation](validation/README.md), [passed checks](validation/live-checks-passed.md) |
| E2 The worker cannot reach the book, trusted Git or Grafana | passed | `docs/live-checks/A7-worker-book-isolation.md`, `docs/live-checks/A7-grafana-login.md` |
| E3 The deployer brings a preview up, refuses escapes, rolls back | passed 2026-11-28 on c3ce144 (V2) | [passed checks](validation/live-checks-passed.md), "Deployer on a real Docker engine" |
| E4 A job whose worker dies runs again once | passed (V3) | `docs/live-checks/G5-shutdown-reason.md` |
| E5 A Slack idea ends in a released change with an evidence card | passed 2026-11-28 to 2026-11-29 (V4, tasks #1010, #1011, #1014) | `docs/live-checks/V4-human-merge.md`, `docs/live-checks/V4-acceptance-screenshots.md` |
| E6 A failed smoke rolls back and a revert pull request removes the commit | passed 2026-11-29 (V5, #1018) | `docs/live-checks/P6c-revert-after-rollback.md` |
| E7 The owner reads the night in one digest | passed 2026-11-29 (V6) | `docs/live-checks/V6-digest-health-review-plan.md` |
| A real tenant gets product code through the factory | market-brain tasks 1038, 1051, 1053 and 1054 released, 2026-12-02 to 2026-12-03 | `docs/status.md` |

| The final end-to-end validation | passed 2026-12-04 on `factory-stable-2026-12-04.2` for the tenant path (UI, local deploy, cancel, door, memory); the factory's own task 1071 stopped on a worker defect and, after the fix (#640), reached a pull request with green CI and the Verifier's pass (#659) | [final validation](validation/final-2026-12-04.md) |

Individual live checks: 28 of 98 files in `docs/live-checks/` say `passed` and 1 says `failed` (count of 2026-12-04).

## What was not checked live

- The merge of the factory's own pull request #659: it waits for the owner's Approve.
- 69 individual checks are pending, most of them Lead and chat details (N9 to N27) and phase 6 leftovers (P5a, P6a, P6d, P7, P8). They are open items in the follow-ups.
- The evidence of the validation spans commits 4ddf773 to 5c33066, not one tag; the owner accepted it on 2026-11-29.
- A real tracker (the projection ran on a twin), voice and #support are not built or not checked.
