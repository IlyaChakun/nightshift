# AGENTS.md

Every project has an `AGENTS.md` at its root from its first task: the one file an agent or a new
person reads first. It is an index of about 100 lines, not a manual.

## What it holds

1. What the project is, in two or three sentences, and a link to `docs/how-we-work.md`.
2. Commands: setup, run, the one `verify` command that checks everything, how to run one test.
3. Layout: one line per top-level directory, what lives there.
4. Rules the tools do not enforce, short, one per line.
5. Where the documents are (see "Documents" in `docs.md` beside this page).

## When it changes

- The onboarding pull request writes it; on a repository without it, Lead or the owner adds it.
- A change that adds a top-level directory, a command, a document kind or a rule needs an update.
  `AGENTS.md` is a protected path that Builder cannot change: Builder names the update in its pull
  request summary, and Lead or the owner makes it in a separate small pull request. A stale line is
  a defect, like a broken test.
- A directory with its own rules gets its own short `AGENTS.md`; the root links it.
- Detail goes into `docs/` and is linked, never copied: one fact in one place.
