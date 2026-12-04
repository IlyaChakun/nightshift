---
status: proposed
date: 2026-12-04
---

# Project knowledge lives in the tenant repository and grows by pull request

## Context and Problem Statement

The factory was meant to know a project better with every task: its product, its components, its decisions and its traps. On 2026-12-04 it holds 281 documents and none of that (`docs/research/factory-value.md`). The memory page takes only the owner's words. Agent notes (108) stay `proposed` and no prompt reads them. Lessons need learn, which is not wired. Builder is sent back when it writes `LEARNINGS.md`, a protected path. Each rule guards against memory poisoning (design section 13); together they leave no path by which knowledge grows without a person writing it. A task through the factory is then a plain agent session with more steps: slower in both measured A/B tasks, with no measured gain.

How does project knowledge accumulate on its own, stay reviewable, and reach every role and every harness?

## Considered Options

- Knowledge files in the tenant repository, updated by a record step through a pull request
- Grow the book: more document kinds, notes promoted by learn, embeddings
- The harness's own memory in the worker
- No knowledge layer: cut the factory to queue, gates and pull request

## Decision Outcome

Proposed option: "Knowledge files in the tenant repository", because git already gives review, history, revert and a reader that needs no retrieval: the harness opens files. It is accepted only if the replay test of plan item K12a shows a gain; if not, another format is tested (decision 29).

- **Knowledge pack.** One folder in the project repository with three kinds of file: the product (what it is for, its users, its terms), the components (what each owns, where it starts, what it depends on, its traps) and lessons (what failed, why, what to do). A short index names every file with one line. Each entry names the task it came from. Sizes are capped; a full file takes a new entry only by merging or dropping one.
- **Record step.** After a task's pull request merges, code starts one Lead job in record mode with the merged diff, the spec, the handoff decisions, the task's check failures and its agent notes that every role may see. The result is a patch that touches only the pack. Code refuses anything else, anything over the caps and any entry without a source task. The patch opens as its own pull request and merges by the tenant's review mode.
- **Reading.** Lead, Builder and the Verifier get the index in the prompt, marked as data and capped in words. They open the files themselves. A plain agent session in the same repository reads the same files, so the knowledge is not locked into the factory.
- **Trust.** Text an agent wrote reaches a prompt only after it merged into the tenant repository by pull request, the same path its code takes. The record step reads only the task's own diff, spec and check output: never tickets, the web or previews. Notes of the Verifier and Lead are left out, since they may describe hidden scenarios. The pack authorizes nothing (design section 28). The protected paths stay as they are; the pack is not one of them.
- **The book.** `documents` indexes the pack from git like any other project document. The memory page stays for what the owner said; a fact that holds for one task only is not written to it (plan item K11b).
- **Updates, not appends.** The record step edits or drops existing entries before it adds one, and never rewrites a file whole.

### Consequences

- Good: knowledge grows from work already done, with no line written by the owner; a person reviews it as a diff and reverts it with git.
- Good: it serves the `claude`, `codex` and `api` harnesses alike, and the team's own sessions.
- Bad: one more model job and one more pull request per task. The record step runs after the merge, so it adds no time to the task itself; its cost is measured in K12b.
- Bad: a wrong entry misleads later tasks until someone notices, as the unscoped memory fact did. Entries name their source, the caps keep the pack small enough to read, and K12c reports entries that a later failure contradicts.
- Bad: it relaxes "text an agent wrote never enters a prompt". That is a protection of the factory, so the owner decides (`docs/decisions.md`, question 28).
- On acceptance the design changes with the code: sections 13 and 28, and `schemas/project.json` for the place of the pack.

## Pros and Cons of the Options

### Grow the book

- Good: no change to the trust rule; learn was designed for it.
- Bad: it is the path taken so far, and after two weeks no stored document changed a task's result. The knowledge stays invisible to people and to a plain session, and promotion still needs a model to judge notes, which is the same trust question in a place nobody reviews.

### The harness's own memory

- Good: nothing to build; Claude Code keeps notes per project by itself ([memory docs](https://code.claude.com/docs/en/memory), read 2026-12-04).
- Bad: the notes live on one machine in one harness's format, outside review and outside the repository. The Verifier would read what Builder wrote unchecked, and a tenant on another harness would get nothing (ground rule 3).

### No knowledge layer

- Good: the least work; removes the memory page, notes and lesson cards, which cost attention and show no gain.
- Bad: the factory then never beats a plain session on a single task, and keeps only unattended batches and gates as its reasons to exist. The owner ruled it out on 2026-12-04 (decision 29): a K12a without gain rejects this format, not the knowledge layer.

## More Information

Prior art is in `docs/prior-art.md`, "Durable project knowledge and self-improving skills". The thresholds in K12a are chosen, not measured.
