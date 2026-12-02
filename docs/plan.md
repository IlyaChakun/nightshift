# Plan

The owner's one-page plan: each phase, its state and folder. "Done" criteria: `docs/design.md`, section 22. Limit: 60 lines and 800 words.

## Current phase: 5 — Lead: planning and support

Phases 0–4 are closed in code; phase 6 leftovers run beside phase 5 (decision 16). Open owner decisions: `docs/decisions.md`.

## Focus until market-brain ships its first product code

Owner, 2026-12-02: no new phase, stream or design section; the items in [`plan/focus.md`](plan/focus.md) stay frozen.

## Phases

| Phase | State | Work, status and Done criterion |
|---|---|---|
| 0–2 Skeleton, book, runner | closed | none open; live drill passed 2026-11-25 |
| 3 Builder, checks, gates | built | [`plan/phase-3/README.md`](plan/phase-3/README.md) |
| 4 Standards and the document quality loop | closed | [`plan/phase-4/README.md`](plan/phase-4/README.md) |
| 5 Lead: planning and support | current | [`plan/phase-5/README.md`](plan/phase-5/README.md) |
| 6 Verifier, preview, production | Done criterion met live 2026-11-29; leftovers | [`plan/phase-6/README.md`](plan/phase-6/README.md) |
| 7 Self-improvement | frozen | [`plan/phase-7/README.md`](plan/phase-7/README.md) |
| 8 The `team` profile | frozen | [`plan/phase-8/README.md`](plan/phase-8/README.md) |
| 9 Hybrid search on | frozen | [`plan/phase-9/README.md`](plan/phase-9/README.md) |
| 10 New projects, multi-repository tasks, dark mode | frozen | [`plan/phase-10/README.md`](plan/phase-10/README.md) |

Cross-phase owner requests:

| Stream | State | Work and status |
|---|---|---|
| Several tenants and agent-made configuration (ADR 0015) | open, partly frozen | [`plan/tenants/README.md`](plan/tenants/README.md) |
| Other doors besides Slack (ADR 0006) | open, partly frozen | [`plan/doors/README.md`](plan/doors/README.md) |
| Limits and the night queue (ADR 0012) | frozen (L6) | [`plan/limits/README.md`](plan/limits/README.md) |
| Short documents and their budgets (owner, 2026-11-26) | frozen (D4) | [`plan/docs-budget/README.md`](plan/docs-budget/README.md) |
| Architecture planes in code (owner, 2026-11-27) | done 2026-11-28 | [`plan/architecture/README.md`](plan/architecture/README.md) |
| Go code quality (owner, 2026-11-27) | open (G8 live check) | [`plan/go-quality/README.md`](plan/go-quality/README.md) |
| MVP validation on the Mac (owner, 2026-11-28) | closed 2026-11-29 | [`plan/mvp-validation/README.md`](plan/mvp-validation/README.md) |
| Journeys before upgrades (owner, 2026-11-29) | open | [`plan/journeys/README.md`](plan/journeys/README.md) |
| Memory and planned steps | proposed | [`plan/knowledge/README.md`](plan/knowledge/README.md) |
| Live checks owed by merged work | open | [`plan/live-checks.md`](plan/live-checks.md) |

## How the plan is kept

- One phase or stream, one folder under `docs/plan/`. Its `README.md` holds the "Done" criterion, the "Status" block (last done, next, open) and the items. The session working on the phase owns that file: it ticks items, adds items that follow from the design, and rewrites "Status". Parallel phases edit different files, so they do not conflict.
- A session that does not own a phase proposes an item as a new file in that folder, `<id>-<topic>.md`: a title, a line `State: proposed`, the source, what to do, how to check. A new file never conflicts. After the owner agrees, the phase's session adds the item line to its `README.md` and sets `State: open`, then `State: done`.
- This file changes only when a phase starts or closes, and when a folder is added. It holds no item and no count.
- One item = one PR, under ~400 changed lines; tick it in that PR. Add an item only if it follows from the design and the owner agreed. A session that needs an item in a phase it does not own proposes it as an item file.
- Limits are per file: this file 60 lines and 800 words, each `README.md` and `live-checks.md` 200 lines and 4000 words, an item file 80 lines and 800 words (`scripts/repo-check.sh`). A file that outgrows it is split by topic, never compressed.
- Item ids are unique inside a folder. Start a folder from an existing one.
- `docs/status.md` holds only what holds across phases. A phase's own last done and next step go in its "Status".

## How threads are run

- One thread works one phase or stream folder and ends when its batch is merged. A new phase or stream gets a new thread.
- Hand off when any trigger fires: about 4 hours, about 10 merged PRs, context near half the window (about 250k tokens), a usage-limit stop, or a phase boundary. The numbers are chosen, not measured (`docs/retro/2026-11-26-long-threads.md`); `scripts/thread-size.sh` checks the first three.
- A handoff is the rewritten "Status" block of your file and a brief of at most 10 lines to the coordinator: goal, next item, files owned, open PRs, what not to touch. Merge or close your PRs first. The brief names the next item, base SHA, branch or PR, verification evidence and open risks. Use it in a fresh thread when authorized.
- Phases run in order. A later phase starts early only when the earlier one has live checks left and nothing else; it is named here. Today: phase 6 leftovers beside 5 (decision 16).
- At most two threads change the repository at once, on files their briefs name as disjoint. Research, review and live-check threads never push to another thread's branch.
