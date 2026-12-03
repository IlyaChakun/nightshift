# Is the harness more than a wrapper?

> Verdict (2026-12-02): on the control side yes, on the knowledge side not yet. State, queue, gates, isolation and doors are real and ran live. What the vision calls memory is thin: the search index holds only each task's first request, only Lead reads it, and nothing a finished task taught is kept in a findable form. The largest gap is elsewhere: a step that was already planned is specified again from zero. A code audit, not outside research.

## Problem

The owner's vision: the factory keeps context, has a database and a queue, recalls its decisions, has memory, best practices, default and tenant skills, one intake for every interface, and runs dark on well-planned tasks. Without them the Go service only wraps a model call.

## What exists

Status words: **live** ran on a real stack; **fakes** has tests only; **designed** is text only; **missing** is neither.

| Mechanism | Status | Evidence |
|---|---|---|
| Task history in the database | live | `book.events` (append-only), `jobs`, `artifacts`, `harness_sessions`; the MCP tool `task_timeline` returned task 1038 with every move, job and cost |
| Queue | live | `book.jobs` with leases, River for the outbox, the night queue (`internal/control/doors/addtask.go`) |
| Project memory page | live | `internal/knowledge/memory`, put into Lead's and Builder's prompt (`dispatch/lead.go`, `dispatch/build.go`); task 1038 shows `memory.accepted` and `memory.refused` |
| Search before a new task | fakes, Lead only | `dispatch/similar.go` puts up to five hits into Lead's prompt; its live check is pending (`docs/plan/live-checks.md`, "Lead uses the book search and the project memory") |
| What search can find | task requests only | the only writers of `book.documents` are `similar.go` (kind `task`, first request, 2,000 characters) and `hidden.go` (hidden scenarios) |
| Task outcomes, decisions, ADRs, PRs, lessons in the index | designed | section 13 names them; no code writes them; no indexer job exists |
| Recall for Builder and Verifier | missing | their prompts carry no search part; the MCP door has no search or memory tool |
| Agent notes | write-only | `jobserver/memory.go` stores `notes[]`; `ListNotes` has no caller |
| `book.decisions` | unused | `RecordDecision` is called only by a test; decisions live in `events` |
| Lessons loop | missing | `internal/evolution/learn` clusters findings and nothing imports it |
| Recall across tenants | designed as a person's PR | section 28 forbids tenant text flowing up; no factory-scope documents are searchable |
| Best practices | fakes, gates live | `standards/industry/*` becomes Builder's checklist (`dispatch/build.go`); live check G8 pending |
| Default skills | live | 17 own and 4 vendored, pinned by SHA, listed in `roles/*.yaml` |
| Tenant skills | partly | `.nightshift/roles/<role>.yaml` adds instruction files and ids from the shared set (`dispatch/roleoverride.go`); a skill folder in the tenant repository is designed only |
| One intake | live for Slack, CLI, MCP | every door creates the task in `internal/control/doors`; a tracker door is missing (`adapters/tracker.go` builds only `fake`) |
| Dark mode | fakes | review modes and SLA auto-merge exist (`assurance/policy/review.go`); autonomy follows the blast radius of the diff, not how well the task was planned |

## What the live run shows

Task 1038 (market-brain, step 0.1.1, 2026-12-02) took a step that already had a card in the tenant's plan file. Read from its timeline:

- 11 Lead jobs, $5.17 by the timeline's job costs, 6 replies rejected by reply and coverage gates and 1 failed, from 12:45 to 13:49 UTC, before Builder ran for 25 seconds and escalated. The second Builder job failed on the toolchain. No code was written.
- A second approval after a revisit expanded the spec again: `T-2` became task 1040 while task 1039, the first `T-2`, stayed queued. The run was on a tag without N18 (#549): on `main` a task of an expanded spec accepts only a spec of its own single task (`checkPartSpec` in `dispatch/partspec.go`), which closes this path; its live check is pending.
- The local side of the A/B opened a green pull request for the same card in 27 minutes with no question (the A/B sheet; not rechecked here).

So the first product step lost on planning overhead, not on missing memory.

## Fit: where the harness beats a local session today

- Unattended work: side effects in code, a worker without tokens, budgets, an independent Verifier.
- A durable timeline per task with cost, readable from chat and MCP.
- Intake from a phone, the night queue, the morning digest.

A local session has the repository, its instructions, skills and a memory folder. Until the index holds outcomes, the factory knows nothing about a tenant that such a session does not.

## Linear as task memory

**Verdict: not by default.** Keep the book as the source of truth and the tracker an optional projection (design section 3).

- Memory is what reaches a prompt. The worker never holds a tracker token, so tracker text would still pass through `nightshift` and our index. The index is the missing part, not the tracker.
- The book already holds more than a tracker would: every job, cost, rejection and owner answer.
- A tracker by default means an account, a secret and an egress host for every instance: three "Ask before you do it" items and a vendor in the core path. Symphony uses Linear as its state machine; `docs/prior-art.md` records why we do not.
- It fits as a door and a board for a tenant whose team already lives in a tracker. Build the adapter with that tenant. A solo tenant that wants a board can get GitHub issues with the token the factory already has.
- Unverified: what Linear's agent features and free plan allow today. If they turned out to give search over issues for free, the argument about tokens and the index would still hold.

## Proposals, by value over cost

1. **Planned fast path** (largest effect on the measured waste). A task that cites a step card in the tenant repository with acceptance criteria uses the card as the spec: one Lead pass that fills the spec fields from the card and asks only what the card leaves open, with no coverage check of the owner's message against a spec that quotes the card. This is the "dark mode for well-planned tasks": autonomy tied to the plan's quality. Needs a design change and an ADR.
2. **Task outcome documents.** On `released`, `canceled`, `escalated` write one `task_outcome` row from the book, without a model: request, spec goal, pull request, result, why it stopped, the owner's answers. Backfill from `events`. One small PR; it makes everything else in this list possible.
3. **Hits for Builder and Verifier.** Reuse `similarNote` over outcomes and findings on the same paths.
4. **Search and memory in the MCP door**, so the owner's own agent asks the factory "did we do this".
5. **Factory-scope lessons.** Tenant-neutral lessons, added by a PR to `nightshift`, searchable by every tenant. The toolchain failure of task 1038 (a lockfile declared and absent) is one.

Drop or decide: stop collecting `notes[]` until something reads them; remove `book.decisions` or write it; keep embeddings frozen until the 20-question search eval exists.

## Strongest counter-argument

Memory pays after dozens of tasks; market-brain has eleven. Proposals 2 to 5 cannot move the A/B this month, and `events` is append-only, so outcomes can be backfilled at any later date. By the focus rule only proposal 1 follows from a real tenant run. The honest order is 1 now, 2 next because it is small, the rest after the first product step merges. If the A/B still shows the factory losing on small and planned tasks after proposal 1, cut Lead to one pass for every task and keep the factory for the unattended queue, gates and the timeline.

## Sources

No outside page was read for this note. Prior systems: `docs/prior-art.md` (Symphony, Sortie and Cyrus for tracker adapters; LangMem, mem0, Zep and Letta for memory types). Earlier audits this builds on: the plan freeze of 2026-12-02 (PR #548) and the A/B of the factory against a plain session.

## Basis

**Checked:** `internal/knowledge/search/search.go`, `internal/knowledge/memory/memory.go`, `internal/control/dispatch/similar.go`, `hidden.go`, `lead.go` (prompt assembly), `build.go` (prompt suffix, standards), `roleoverride.go`, `internal/control/jobserver/memory.go`, `internal/execution/runner/context.go`, `internal/adapters/tracker.go`, `internal/assurance/policy/review.go`, the migrations and query names under `internal/data/book`, `grep` for every writer of `book.documents`, `book.decisions` and caller of `ListNotes` and `internal/evolution/learn`, `docs/design/04-knowledge.md`, `docs/plan.md`, `docs/plan/live-checks.md`, the MCP tools `recent` and `task_timeline` for task 1038 on 2026-12-02.
**Inferred:** that a skill folder in a tenant repository is not loaded (read from `roleoverride.go` and `context.go`, not run); that default skills are used live (roles list them; no transcript opened); that the planned fast path would remove most Lead runs (not measured).
**Not verified:** nothing was run on the Mac; the memory page content of market-brain was not read; Builder and Verifier gates were not audited; Linear's current features.
**Confidence:** high for the status table, medium for the proposals' effect.
