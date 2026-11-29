# Documents

A project keeps its documents from the first task, the way a senior engineer would: few files,
each with one job, easy to find by name.

| Kind | Where | Starts when |
|---|---|---|
| How we work | `docs/how-we-work.md` | onboarding |
| Architecture: the parts and how they talk, one diagram | `docs/architecture.md` | the first task that adds a second part |
| Decisions | `docs/adr/NNNN-<topic>.md` (MADR) | the first choice between real alternatives |
| How to run, deploy, recover | `docs/runbook.md` | the first thing a person runs |
| Lessons | `LEARNINGS.md` | the first lesson (see `notes.md` beside this page) |

## How to write them

- Summary first: the first lines say what the reader needs; detail follows.
- One fact in one place; link instead of repeating.
- Written as current: no "v2", "was" or "new" in a heading.
- A change to behaviour updates the document that describes it in the same pull request.
- Plain words, short sections, headings a search finds. A diagram where flow matters.
