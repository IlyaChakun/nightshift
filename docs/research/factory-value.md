# What the factory gives over a plain agent session

Audit of 2026-12-04, asked by the owner: after two weeks the factory shows no development value. **Verdict: the owner is right about memory, skills, self-improvement and self-development. The control side (queue, gates, pull requests, supervisor, doors) works, but no number shows that a task through it ends better than one in a plain Claude Code session, and two measured tasks ended slower.** The decision that follows is ADR 0038; the items are `docs/plan/knowledge/K11-memory-fixes.md` and `K12-knowledge-proof.md`.

Evidence: the book of the stable instance read on the owner's Mac on 2026-12-04 (by the validation thread's report, project file `memory.md`; its SQL was not rerun here), the two door connectors, the A/B sheet (project file `ab/factory-vs-local-2026-12.md`) and the code on `main` at 61c18f4.

## Promise against reality

| Promise (design section) | Built | Used in real tasks | Shown to help |
|---|---|---|---|
| Project memory page (13) | Yes | 21 facts, all captured by Lead from owner messages: 18 on the first real tenant, 3 on the sandbox, none on `nightshift`. `/ns remember` was never used | No number. One measured harm: a fact without scope ("The line must be in Russian") made Builder ignore the task's exact English text (sandbox task 1072) |
| Business context, component map | Not built. The page "holds no findings, lessons or task history" by design, and nothing else holds a product or component description | Not applicable | Door search for "how is the API structured Connect PostgreSQL" on the real tenant: 0 hits |
| Task outcomes in Builder's and the Verifier's prompt (13, K5) | Yes | 38 of 59 Builder jobs on the real tenant, 3 of 3 on `nightshift` | No. `earlierWork` prints the search quote, which is the start of the outcome, so each line repeats the title three times and is cut before the result. Job 346 of task 1071 got task 1000 and did not learn that it ended on the same verify failure |
| Agent notes (13, K7) | Stored | 108 notes (52 gotchas, 16 lessons, 34 tool gaps, 6 decision hints), all `proposed`, read by no prompt | No: nothing promotes a note, because learn is not wired |
| Factory lessons (13, K6) | Yes | 3 cards, written by hand | No number |
| Nightly learn, fix ladder, trial rules (10) | `internal/evolution/learn` clusters findings; no package imports it | Never ran | No |
| Polygon of 10 reference tasks (10) | 1 task (`evals/tasks/greeting`) | No skill or prompt change was ever scored on it | No |
| Skills chosen and improved by results (12) | 4 vendored and 17 own skills, a fixed list per role in `roles/*.yaml` | Loaded as listed; no per-tenant skill changed after a failure | No |
| Nightshift is a tenant of itself (10) | Yes | Tasks 1000 to 1004 on 2026-11-25 and task 1071 on 2026-12-04; about 640 pull requests were written outside the factory (estimate from PR numbers) | Task 1071 escalated: the worker's verify fails on a clean `main` (orphaned processes are never reaped), and three Builder rounds were spent on it |
| Roles behind gates (6, 8) | Yes, live | Every task | Mixed. The Verifier caught the Russian line. The one rework on the A/B task was found by the driver, not the Verifier. Lead replies rejected by word and coverage checks cost $2.06 of $8.90 and $4.05 of $28.20 |

## Speed and cost, measured

- A/B, same base commit, same step card: step 0.1.4 took 37 min and $8.90 through the factory, 21 min in a plain session; step 0.1.1 took 6 h 27 min against 27 min (2 h 37 min of that was a stall partly outside the factory). The blind quality review was never done, so quality is unknown on both sides. The sheet's own rule says: a factory that loses on owner time in two of three task types is cut to its core. Two tasks are measured; both lost.
- Task 1071, from the door's timeline: 34 min from the request to the escalation. 21 min 18 s waited for a person (the spec card, one edit, the approval). Model turns took 6 min 1 s (Lead 1 min 34 s in four jobs, Builder 4 min 27 s in three). Checks took 5 min 28 s. Cost $1.70.

The time goes to waiting for a person and to checks, not to the models. 

## Why the knowledge side is empty

Each rule was written to stop memory poisoning, and together they close every path by which knowledge could grow without a person:

- no model writes the index, and text an agent wrote never enters a prompt;
- the memory page takes only the owner's own words;
- `LEARNINGS.md` and `AGENTS.md` are protected paths, so Builder is sent back when it records a lesson (task 1044);
- the one promoter, learn, belongs to phase 7 and was never wired.

So the factory stores 281 documents and learns nothing from them. More stores, embeddings or a graph would not change that; one closed loop would.

## Where the factory can beat a plain session

The baseline is strong and improves monthly: Claude Code reads instruction files and keeps its own notes per project on one machine ([memory docs](https://code.claude.com/docs/en/memory), read 2026-12-04). On the wall-clock time of one interactive task the factory cannot win: it adds a spec, a second reader and a human gate. It can win on four things, each with a number.

| Claim | Measure | Baseline today |
|---|---|---|
| V1. Project knowledge grows with every task and is reused: components, product terms, decisions, traps | Repeat-task test: a second task in the same component against the first: Lead questions, Builder returns, tokens read, time to a green verify. Share of jobs that got a knowledge entry | No knowledge exists; not measured |
| V2. A failure is not repeated | Recurrence: tasks that stop for a reason an earlier task of the tenant stopped for | 1071 repeated 1000 |
| V3. Work without the owner | Owner minutes per merged task; tasks merged with no owner message between Approve and merge | 2 to 8 min per task (estimate rule of the A/B sheet), 0 in the plain session |
| V4. Gates catch what one session misses | Blind review of both sides of an A/B pair; defects found within 7 days; share of send-backs that named a real defect | Not measured |

**Strongest counter-argument to V1:** a study of repository context files found no gain in task success and over 20% more cost ([Evaluating AGENTS.md](https://arxiv.org/abs/2602.11988), by a search summary of 2026-12-04; the page was not opened). More text in a prompt is not knowledge. So V1 is tested on replayed tasks before anything is built (K12a).

## Options

1. **Prove, then build (chosen by the owner, 2026-12-04).** Fix what is broken in what exists (K11), test V1 by replay with a hand-written knowledge pack (K12a), build the automatic part only on a gain (K12b, K12c). Without a gain that form of knowledge is dropped and another is tested the same way; the knowledge layer stays.
2. **Cut to the core (rejected by the owner).** Queue, gates and pull request only, interactive work in plain sessions. The A/B rule points here, but a wrapper around an agent is not the product: the product is one Go application that gathers development, with memory and search, behind one interface.
3. **Stop (rejected).** Archive the service and keep the repository rules.

## Prior art

- Opened 2026-12-04: [Claude Code memory](https://code.claude.com/docs/en/memory). The agent writes notes per project on one machine; an index (200 lines or 25 KB) loads at start, topic files on demand. We take the index with files on demand, in the tenant repository.
- Search summaries of 2026-12-04, pages not opened (the session's egress refused the hosts), direction only: [Agentic Context Engineering](https://arxiv.org/abs/2510.04618) (a playbook grown by small edits from execution feedback, never rewritten whole); [Ratchet](https://arxiv.org/abs/2605.22148) (a skill library decays without retirement and a size cap); [Devin Knowledge](https://docs.devin.ai/product-guides/knowledge) (the agent suggests knowledge, a person approves).

**Checked:** `docs/design/04-knowledge.md`, `06-evolution.md`, section "Skills" of `03-execution.md`; `internal/control/dispatch/earlier.go`, `build.go`; importers of `internal/evolution/learn` (none); `evals/tasks/`; `roles/builder.yaml`; the doors' `task_timeline` 1071, `memory` and `search` on 2026-12-04; the A/B sheet. **Not checked:** the SQL counts (taken from the validation thread's report); whether the first real tenant keeps skills of its own (its repository is outside this session's access); quality on either A/B side. **Inferred:** the cause in "Why the knowledge side is empty", from the design rules and the code. **Confidence:** high on what is stored and read, medium on the cause, low on whether V1 holds, which is why it is tested first.
