# Who checks Lead

What stands between a wrong Lead answer and the owner's Approve, read from the code and from two real task histories on 2026-12-02, and what to build next. Outside systems: `safety-nets.md` (no new source was read for this note).

## Verdict

- The form of a Lead reply is checked well, in code, on every reply. Its judgment is checked before Approve by nobody but the person in the owner's seat. After Approve, Builder's gates and the Verifier catch part of a wrong spec, at the price of a build.
- Nothing measures Lead over time. The book holds every event needed, and no counter reads them. The frozen Lead cases are graded on form only, and no run of them is recorded for the two changes of `roles/lead.md` on 2026-12-02 (#546, #554).
- On the first real tenant, one spec card of six passed clean. All five misses were rule-shaped: the spec asked for something the factory's own rules forbid or require. None was a misreading of the owner or an invented fact.
- So the next step is to measure and to turn each real miss into a frozen case, not to add a second model before Approve. Plan items N20, N21 and N22 in `docs/plan/phase-5/`.

## What checks Lead today

Read in the files named; "live" means it ran on a real tenant in the histories below.

| Check | Where | Catches | Does not catch |
|---|---|---|---|
| Reply schema and chat rules: type, options, `understood`, lengths | `internal/control/leadreply/leadreply.go` | a malformed or rambling reply (live) | a wrong content |
| A basis is required; low confidence with a recommendation goes back | `checkBasis`, same file | advice with no source named | whether the named source exists or was opened |
| Each `source_quote` is in an owner message | `internal/control/dispatch/specquote.go` | a criterion put in the owner's mouth | a criterion without a quote; it shows as Lead's addition on the card |
| Numbers, names and negations of the owner are in the spec | `coverage.go` | a dropped constraint (live, with false alarms on references) | a changed meaning |
| Memory lines need a quote of the owner or a repository file | `leadmemory.go` | an invented durable fact (live: two lines refused) | a true quote read wrongly |
| `duplicate_of` names a live task of the tenant | `similar.go` | an invented task number | |
| Task graph, one-task rule for a part of a spec, protected paths | `deps.go`, `partspec.go`, plan item N18 | a spec the queue or Builder cannot run | other factory rules, such as dependency records |
| PRD and ADR drafts pass doc-lint | `docloop.go` | a document off its template (live) | a wrong decision in it |
| Second reader of the owner's words | `reading.go`, role `reader` | a shared misreading | nothing today: it runs only with a provider chain for `reader`, no tenant file in the repository names one (the owner's instance was not read), and no case measures it |
| Verifier compares the change, the spec and the owner's words | `roles/verifier.md` | a spec that differs from the owner's latest words | a spec that is wrong and matches them; it runs after the build |
| Frozen Lead cases | `evals/lead/cases.yaml`, 16 cases | a broken chat rule, when someone runs them | the `must` lines: `nightshift eval run --role lead` prints them and grades only the form, `expect`, `keep` and `drop` |

## What the real runs show

market-brain tasks 1037 and 1038, from their timelines through the MCP door, 10:00 to 18:07 UTC on 2026-12-02. The instance ran a tag from before N17 to N19 (inferred from the 25-word rejections).

| Number | Value |
|---|---|
| Lead jobs | 28 (11 and 17) |
| Jobs sent back or failed by a check | 19 of 28, all on form or the coverage list |
| Spec cards shown | 6 |
| Passed clean (approved, built, no correction) | 1 |
| Corrected with Edit before Approve | 3: protected paths twice; an ADR list that disagreed with a criterion, with a stale merge line |
| Approved, then stopped in Builder and sent back with Revisit | 2: dependencies without a research record, Go then npm |
| Misses caught by a check before Approve | 0 |

The three Edits came from a person reading the card. The two Revisits cost a Builder run each. N18 (#549, #551) has since told Lead the protected paths and the pinned tools. The dependency rule is in Lead's skill `build-vs-buy`; Lead applied it to no dependency in the first spec and to the Go ones only in the second, and no frozen case covers it.

## Options weighed

| Option | For | Against | Decision |
|---|---|---|---|
| Lead numbers from the book (N20) | code only, no model cost; shows whether any later change helps | counts corrections, not their cause | build first |
| Real misses as frozen cases, graded and run on every Lead prompt change (N21) | the design already asks for it (section 20); the cases and the runner exist | a live run uses the subscription, so it runs on the owner's machine, not in CI | build second |
| Paths in a basis must exist (N22) | closes the one evidence claim nobody checks; code only | no invented path was seen in the two histories | build third, small |
| A second model reviews the spec before Approve | a judgment check that does not need the owner | one more model job per spec on an instance that runs one session at a time; all five real misses were rule-shaped and are cheaper as a prompt fact or a code check; `reader` was built on the same hope and never measured | not now; see the rule below |
| Lessons from past tasks in Lead's prompt | Lead stops repeating a miss | planned already: task outcomes and factory lessons are K3 and K6 of `docs/plan/knowledge/` | no new item |

Rule for the second model: revisit when N20 shows at least 10 spec cards on a build with N17 to N19, the clean share is under 70%, and the misses are judgment, not rules. Then measure a Verifier spec review and the `reader` on planted cases of N21 before any tenant gets them. The thresholds are chosen, not measured.

## Not verified

- Lead's replies were not read for invented facts; the timelines show the events, not every sentence.
- Two tasks of one tenant in one day are a small sample.
- Whether N17 to N19 raise the clean share is unknown until N20 counts a run on a newer tag.
