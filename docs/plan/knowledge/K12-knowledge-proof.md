# K12. Prove that project knowledge pays, then make it grow by itself

State: proposed

K12a is deferred to the week of 2026-12-07 as a separate piece of work, after the weekly usage limit resets (the owner, 2026-12-04 13:18 UTC); the run steps are written and wait. K12b and K12c stay proposed until K12a shows a gain and question 28 is answered.

Source: the owner, 2026-12-04, and the audit [`docs/research/factory-value.md`](../../research/factory-value.md); decision: ADR 0038 (proposed). Order: K12a decides whether K12b and K12c are built at all. Thresholds below are chosen, not measured.

## Items

- **K12a. Replay test: the same tasks with and without a knowledge pack.** No factory code changes.
  - Tasks: three merged tasks of the first real tenant, each inside one component, each with a later task in the same component. A task is the base commit, the request as the owner wrote it, and the merged pull request's tests as the hidden check. The task files stay outside this repository, beside the eval results (ground rule 1). If the eval runner (`cmd/nightshift/evalrun.go`) cannot read tasks from another folder, that is the first change; it is test tooling.
  - Arms: A is the repository at the base commit. B adds a knowledge pack (product, components, lessons, an index; shape in ADR 0038) written by a session only from the repository at that commit and from agent notes dated before it, so the pack cannot hold the answer.
  - Runs: Builder on the tenant's usual provider, three runs per task and arm (18 runs), since one run proves nothing about a model.
  - Measures, from the job records: the hidden check passes; total and cache-read tokens; turn time from timestamps; tool calls before the first edit.
  - Gain (chosen): B passes at least as often as A, and the median of tokens or of turn time falls by 20% or more; or B passes more often. Anything else is no gain.
  - No gain: this pack format is rejected, K12b and K12c are dropped, and the report names the next format or weak spot to test (decision 29: memory, search and the single interface stay).
  - Record: a summary in `docs/live-checks/`, the raw runs outside the repository. The three tasks become polygon tasks of the tenant, the first real ones.
- **K12b. `feat(knowledge): the record step`** (after a gain in K12a and the owner's answer to question 28). ADR 0038: after a merge, one Lead job in record mode proposes a patch to the pack; code refuses a patch outside the pack, over the caps or without a source task; the patch merges by the tenant's review mode; the three roles get the index.
  - Check: T1 on the three refusals; T4: a merged task opens a second pull request that touches only the pack, and the next task's prompts carry the index; T4: a note that only the Verifier may see never reaches the record job.
  - Live: five tasks on a real tenant. Done when the pack changed through factory pull requests with no line written by the owner, and the repeat-task numbers of K12a hold on tasks the pack was not written for. Cost of the record job per task is reported.
- **K12c. `feat(digest): failures that came back`.** SQL over task outcomes and findings, no model: stop reasons and rule ids that two or more tasks of a tenant share within seven days, the top three, in the morning digest, each with the pack entry that names it or "no entry". It is the first caller of `internal/evolution/learn`. It proposes nothing by itself.
  - Check: T3 with two tasks that stopped for one reason; T4: the digest lists them.
  - Live: the digest on the stable instance after a planted repeat on the sandbox. The number to watch is tasks that stop for a reason an earlier task stopped for; it should fall after K12b.

## Skills that improve themselves

Not built now. The lessons file of the pack is the first honest form of it: a failure becomes text that the next task reads. A skill that rewrites itself needs a score to accept or reject the change (design section 10), and the polygon holds one synthetic task. K12a gives it three real ones; a skill loop is proposed only after K12c shows which failures repeat.

## Not built whatever K12a shows

Embeddings and hybrid search (phase 9), a graph, another store, a memory service, more document kinds.
