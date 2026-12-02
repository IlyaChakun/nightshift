# Stream — the factory remembers and plans once

Owned by the session working on this stream; another session proposes an item as a new file here. Rules and limits: `docs/plan.md`. Source: the owner, 2026-12-02, after the audit [`docs/research/harness-value.md`](../../research/harness-value.md): the search index holds only each task's first request, only Lead reads it, and a step that already had a plan card was specified again in 11 Lead runs.

Done when: on a real tenant a planned step reaches Builder after at most two Lead jobs; a finished task is found by words of its result from chat, the CLI and the MCP door; Builder's prompt carried an earlier outcome of the tenant in a recorded run; a factory lesson is found from two tenants.

## Status

- Last done: K2 (card mode, its auto-start setting and the replay of task 1038; live check pending); before it K8 and K9.
- Next: K3, task outcomes.
- Open: none for the owner.

## Rules for this stream

- **One reader.** Every search, for a prompt, chat, the CLI or the MCP door, goes through one function in `internal/knowledge/search` that takes who asks (role or door, tenant) and returns what that reader may see. No caller builds its own filter.
- **Code decides what leaves, not a model and not the client.** The tenant comes from the job or the door's token, never from an argument. Kinds, visibility and status are fixed per reader in code.
- **No model writes the index.** Every document is built from the book or from a file in git by Go code. Text an agent wrote stays `proposed` and never enters a prompt.
- **Full text only.** No embedder, no new service, no new egress host (phase 9 stays frozen).
- **Retrieved text is data.** Each prompt part says so, is capped in words and names its sources. It never authorizes an action (design section 28).
- **Tenant text never crosses tenants.** Only factory lessons, added by a PR to this repository, are shared.

## Items

Order: K9, K8 and K2 first; K2 removes the measured waste; K3 makes history findable; K4 to K6 use it. One item, one PR, except where a line says otherwise.

- K1 is not built: the double tasks of task 1038 (1039 and 1040) came from a tag without N18. On `main`, `checkPartSpec` (`internal/control/dispatch/partspec.go`, #549) refuses a second spec with several tasks on a task of an expanded spec, so the path is closed; the proof on a real stack is `docs/live-checks/N18-lead-first-code-step.md`. A second way to reuse the tasks was written, reviewed and dropped as a duplicate of that rule.
- [x] K9. `fix(spec): every task of a split spec carries the spec` — found by reading on 2026-12-02, not run: `specOf` (`internal/control/dispatch/lead.go`) reads the newest `lead.spec` of the task's own events, and `createSiblings` (`deps.go`) gives a new task no such event, so Builder and the Verifier of the second and later tasks of a spec get the title alone, without the goal and the criteria. Built: every later task gets a `spec.expanded` event naming the task the spec was written on; Builder gets the whole spec with its own task marked, the Verifier its task and the goal, Lead (after a Revisit) the spec and the one-task rule, and its quotes count against the first task's owner words. Tasks split before K9 keep no such event and behave as before. T4 `TestEveryTaskOfASplitSpecCarriesTheSpec`. Merged, live check pending: [`K9-split-spec-carries-spec.md`](../../live-checks/K9-split-spec-carries-spec.md).
- [x] K2a. `feat(lead): a planned step is specified once` — the "dark mode for well-planned tasks" (ADR 0031, accepted; design section 6). Built: `plan.cards` and `plan.labels` in `project.yaml`; code parses the cards (`plancard.go`, fuzzed), records the cards the owner's words name before the first spec (`plan.cards` event), and runs Lead in card mode; the quote check reads the cards' goals and criteria as the owner's words, the coverage check asks for every card criterion besides the owner's words, a spec reply is not sent back for its length, and the spec card names the cards. Several cards make one task per card, as Lead writes them. T1 and T4 (`plancard_integration_test.go`: one Lead job to the spec card). Merged, live check pending: [`K2-planned-step.md`](../../live-checks/K2-planned-step.md), with Lead jobs before Builder counted from the timeline.
- [x] K2b. `feat(review): a planned spec starts without the Approve click` — `review.planned_autostart` in `tenant.yaml`, off by default, solo only (the schema refuses it for `team`); the owner switches it by editing the file, as with the review mode. Only the task's first spec, with no owner word after the cards and no warning on the card, and only when the plan files are protected paths. The task starts (code approves as `system:plan-card` and expands the tasks in one transaction), then the card says so without buttons; merge still follows the review mode. Design section 11. T4: one Lead job to `building` with the setting on; the click awaited without it, for unprotected plans, with a warning and after Edit. Merged, live check pending: step 4 of [`K2-planned-step.md`](../../live-checks/K2-planned-step.md).
- [x] K2c. `test(dispatch): replay task 1038's request as a planned step` — a T4 replay (`plancard_replay_integration_test.go`, a Conductor run rather than a `testdata/journeys/` timeline, which only feeds the journey checks): the request's shape and a Russian plan card reach `building` after one Lead job. It found two more false send-backs, both now pointers: the path of the plan file the card comes from, and a section pointer that names its document ("разделе 1.2 README", "README 1.2"). Live check: [`K2-planned-step.md`](../../live-checks/K2-planned-step.md).
- [ ] K3. `feat(search): task outcomes` — design section 13 as written. When a task ends (released, merged by the team, handed off, canceled, rejected, escalated, rolled back), code writes one `task_outcome` document from the book: the request, the spec goal and criteria, the owner's answers, the result and why it stopped, the pull request, rule ids of its findings, job counts and cost. A later end of the same task supersedes the earlier document. A one-time backfill builds outcomes from `book.events` for tasks that ended before. The search reader of this stream's rules lands here. T1 for the text, T3 on Postgres, a T4 assertion. Live check: chat search finds task 1037 by words of its result.
- [ ] K4. `feat(mcp): search and memory, read only` — two read tools on the door, built on the reader of K3.
  - **Search** takes words, optional kinds from a fixed list and a limit of at most 10. It returns title, kind, source, date, a quote of at most 300 characters and whether the document is unverified.
  - **Memory** returns the tenant's memory page as chat shows it.
  - **Who controls the answer.** The tenant is the token's tenant. The door reads visibility `all` only, so hidden scenarios never leave. Text passes the door's masker. Each call is a book event with the actor and the words. Each tool can be turned off per tenant like the other door tools. Neither tool writes; remembering a fact stays a chat command of the owner.
  - T1, T3, and a T6 test that a token of one tenant gets no row of another. Live check from the owner's claude.ai project.
- [ ] K5. `feat(context): earlier work in Builder's and Verifier's prompt` — one prompt part of at most 150 words: up to three outcomes that match the spec goal, and the rules that fired before on the paths the spec names (`book.findings`). Builder reads visibility `all`, Verifier also `lead_verifier`. Only `active` documents. A book event records which documents each job got, which later feeds the search eval of design section 13. T1, T4. Live check: a recorded Builder job whose prompt names an earlier task.
- [ ] K6. `feat(search): factory lessons for every tenant` — a folder of lesson cards in this repository (symptom, cause, fix, how to notice; a word cap; no tenant, repository or person name). `nightshift` indexes them at start under a reserved factory scope; every reader's search adds that scope. A lesson arrives only by a reviewed PR here (design section 28). First cards come from real runs, written neutrally: a lockfile declared and absent, a spec that sends a Builder to protected paths, a stack the worker cannot start. T1 for the card format, T3 that two tenants find the same lesson and neither finds the other's outcome.
- [ ] K7. `chore(book): no dead memory` — agent `notes[]` become `note` documents with status `proposed` (found at the doors as unverified, never in a prompt); `book.decisions`, which nothing writes, is dropped in a migration. T1, T3.
- [x] K8. `feat(pr): the intent line` — source: the owner, 2026-12-02. Every pull request the factory opens for a task starts with one line `Intent:` that code takes from the spec's goal, before Builder's summary (`intentLine` in `internal/control/dispatch/lead.go`), so a reader sees why the change exists first. The task outcome of K3 carries the same line. Built: a task without a spec takes the first line of the owner's request; the line is capped at 300 characters and set in a code span when it holds `@` or `#`, so it mentions nobody and closes no issue. Revert and onboarding pull requests keep their own bodies. T4 `TestThePullRequestOpensWithTheIntent`, `TestAnIntentWithoutASpecIsTheRequest`; the outcome line comes with K3. Merged, live check pending: [`K8-intent-line.md`](../../live-checks/K8-intent-line.md).

## Not in this stream

- Embeddings and hybrid search (phase 9), the nightly lessons loop (phase 7), a tracker adapter (with the first tenant that uses one).
- One tenant reading another tenant's outcomes, public or not: it weakens tenant isolation and needs an ADR and the owner's decision first.
- A write tool for memory on the MCP door.

## Owner decisions (taken 2026-12-02)

1. The stream starts now; the freeze of `docs/plan/focus.md` does not hold it.
2. K2: a planned spec may start without the Approve click on a tenant where the owner turns the setting on; off by default.
3. K7: agent notes are kept as unverified documents.
