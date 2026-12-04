# K11. What the factory already remembers reaches the next task intact

State: proposed

Source: the owner, 2026-12-04 ("памяти нет", there is no memory), and the audit [`docs/research/factory-value.md`](../../research/factory-value.md). These are defects in built work (K3, K5, the memory page), so they fit the feature freeze. Deferred (the owner, 2026-12-04 14:15 UTC): the plan stays, nothing is built now; the owner may drive it himself. Factory specs for K11a, K11c and K11b were written (tasks 1074 to 1076) and canceled unbuilt. Order when resumed: K11a, K11c, K11b, K11d.

## Items

- **K11a. `fix(context): earlier work says how the task ended`.** Today `earlierWork` (`internal/control/dispatch/earlier.go`) prints the search quote, the first 300 characters of the outcome: the title three times, cut before the result. Build each line from the outcome's own fields instead: the result and why it stopped first, then the last handoff's `pending` line, then the title once. An escalated task's line carries the reason a person would give ("verify fails on the base commit"), not only `budget_exhausted`, so the outcome document takes the last handoff's `pending` too. A document named in `context.earlier` is in the prompt, or is not named.
  - Check: T1 on the line (result before title, no repeated sentence, 150 words kept). T4: a first task escalates on a failed check, a second task with the same goal gets a Builder prompt that holds the first one's stop reason.
  - Live: the next `nightshift` task after task 1071 on the stable instance; the job's prompt part names why 1071 stopped. Record it in `docs/live-checks/`.
- **K11c. `fix(build): a check that fails on the base commit is not the patch's fault`.** Tasks 1000 and 1071 both spent every Builder round on a verify that fails on a clean `main` in the worker, and ended as `budget_exhausted`. When the same verify failure comes back a second time, code runs the verify command once on the base commit. The same failing lines there end the task as an environment escalation that says so and quotes them; no third Builder round runs, and the work is kept.
  - Check: T4 with a base commit whose verify fails: two Builder jobs, one base run, an escalation whose text names the base commit. T4: a failure only the patch has still goes back to Builder.
  - Live: recorded once on the stable instance with a planted failing check on the sandbox.
- **K11b. `fix(memory): a fact for one task stays in that task`.** The page holds "AGENTS.md в этом PR не трогай" and "The line must be in Russian": both were about one task, both now apply to every task, and the second made Builder ignore a later task's exact text. Lead's rule already says so (`roles/lead.md`, item 8) and was not followed. Add both messages as Lead eval cases (`evals/lead/cases.yaml`) that expect no `memory` entry, tighten the rule until they pass, and state in Builder's and the Verifier's prompt that the task's own text wins over the memory page.
  - Check: the two eval cases; T4: a spec that contradicts a memory fact reaches Builder with that order stated.
  - Live: replay of sandbox task 1072 on the stable instance: the first Builder round uses the task's text.
- **K11d. `fix(events): every read of memory and search is counted`.** Lead jobs carry search hits and the memory page but write no event; chat `/ns search` and `/ns memory` write none either (`internal/control/doors/chatcmd.go`). Without them the share of jobs that got knowledge cannot be measured. Lead writes the same `context.earlier` event as Builder; the two chat commands write the events the MCP door writes.
  - Check: T4 on a Lead job with hits; T3 on both chat commands.
  - Live: one SQL count per role on the stable instance, no role at zero.

## Not here

- A new kind of memory, a new store, embeddings. See K12 for what comes after these fixes.
- The worker defect behind task 1071 (orphaned processes, `jq` missing): the validation thread owns it. K11c makes the factory say so in one round; it does not fix the worker.
