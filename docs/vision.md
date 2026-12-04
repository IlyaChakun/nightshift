# Vision

> Nightshift is one Go application that gathers the development of a project end to end. The owner states an idea in one interface; the factory knows the project (its product, components, decisions and earlier work), plans, builds, checks and releases the change, and gets better with every task. Building software through it is faster and better than through a plain agent session. It is not a wrapper around an agent CLI, a hosted service or an app builder.

These are the owner's goals as checks. The state of the work is in `docs/plan.md` and its folders; the "Today" column is a dated snapshot, rewritten when a check runs.

## How to use this page

- Every audit, research note, validation report and plan proposal names the goals it serves and measures against their checks.
- A goal that fails its check gets a fix or another approach. Removing or weakening a goal is an owner question in `docs/decisions.md`, never a fallback or a stop rule.
- A proposal starts from the owner's order of 2026-12-04: find the weak spots, fix them, then improve.
- "Built" is not "proven": a goal is met only when its check ran on a real stack (`AGENTS.md`, "Before you finish").

## Goals

| # | Goal | Check | Today (2026-12-04) |
|---|---|---|---|
| G1 | **One interface for the whole path.** From chat, the terminal, the owner's own Claude client or the web UI, an idea goes to production and the owner opens no other tool except for the human buttons | A task from each door reaches `released` with an evidence card | Proven from Slack (MVP claims E5, E6). Door decisions ran live with steps still open (I10). The UI only reads; 3 of 11 screens checked live (W8) |
| G2 | **A dialogue like with a senior colleague.** Lead restates the ask, argues with a weak idea, answers the owner's question first, asks at most three questions | Lead numbers (N20): spec cards approved without an Edit; the Lead cases made from real misses pass | Built. One spec card of six passed clean on the first real tenant (`docs/research/lead-quality.md`). Live checks N9 to N27 pending |
| G3 | **Project memory.** The factory knows each project's product, components, decisions and earlier work, uses them in every task and answers questions about them from the same interface | The search eval of design section 13: 20 real questions, the right source in the top three. A fact given once is not asked again. A second task in a component costs less than the first (K12a) | Stores exist: memory page, task outcomes, notes, lessons. No product or component description exists; project ADRs and documents are not indexed; no gain is shown (`docs/research/factory-value.md`). Work: K11, K12 |
| G4 | **A failure is not repeated.** The owner's edits and every mistake become the cheapest rule that prevents them | Phase 7 Done (design section 22). Tasks that stop for a reason an earlier task stopped for: the count falls | `internal/evolution/learn` has no caller. Task 1071 stopped as task 1000 did |
| G5 | **Skills fit the project and improve by results.** | A tenant adds a skill by pull request and the next job loads it. A skill change is kept or rejected by its polygon score | A fixed list per role: 4 vendored, 17 own. The polygon holds 1 task of the 10 designed; no skill was ever scored |
| G6 | **The factory develops itself.** | The share of merged pull requests of this repository that the factory opened. The exit of the feature freeze (`docs/plan.md`) | Tasks 1000 to 1004 and 1071; about 640 pull requests came from outside it (estimate, `docs/research/factory-value.md`) |
| G7 | **Work goes on without the owner.** A queue, the night, one digest; the owner only decides | Owner minutes per merged task. Phase 10 Done: a week of `low` and `medium` tasks without clicks | The digest is live (E7). In task 1071, 21 of 34 minutes waited for a person |
| G8 | **Faster and better than a plain agent session.** | A/B pairs from one base commit: owner time, wall time, cost and a blind review of both diffs | Two pairs measured, both slower; the blind review was not done |
| G9 | **It works when used.** | Live checks passed against owed. Defects the owner finds in a week (the freeze exit) | 24 of 92 files in `docs/live-checks/` say passed |
| G10 | **A new project connects by config and is run like a top developer's from the first task:** structure, `AGENTS.md`, notes, the owner's quality rules from an interview | Phase 10 Done: connected in under an hour with no factory code change | Built (C6, C10, C11), live checks pending. One real tenant connected |
| G11 | **Safe by construction.** Gates in code, a worker without tokens, production only on a person's button, evidence instead of words | `make drill`; MVP claims E1 to E6 | Proven live (`docs/mvp/README.md`) |
| G12 | **Simple and free of one vendor.** One binary, one Postgres, any harness by a line of config | The architecture test; one role run on two harnesses | Builder jobs ran live on `claude-sub` and `codex-api` (`docs/status.md`) |

## Sources

- Design sections 0 and 1 (the comparison with a harness and the three required properties), unchanged in substance since the first design commit 46d7924 of 2026-11-24; section 22 for the phase checks.
- The owner's words recorded in `docs/research/harness-value.md` ("Problem", 2026-12-02), the feature freeze in `docs/plan.md` and the order of work in `docs/decisions.md` (2026-12-04).
- Owner requests behind single goals: ADR 0006 and ADR 0034 (G1), ADR 0015 and plan items C10, C11 (G10), ADR 0031 (G7), ADR 0038 (G3).

**Checked (2026-12-04, main 2359e7a):** the files above; importers of `internal/evolution/learn` (none); `evals/tasks/` (one task); `skills/own/` and `skills/vendor.yaml`; `Status: passed` lines in `docs/live-checks/`. **Not checked:** the task and pull request counts of G6 and G7 and the A/B times of G8, taken from `docs/research/factory-value.md`. **Confidence:** high on the goals, medium on the snapshot.
