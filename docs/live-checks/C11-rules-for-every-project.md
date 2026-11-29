# C11 — rules every project gets from its first task

Plan item: C11 in [`docs/plan/tenants/README.md`](../plan/tenants/README.md). The cards in `standards/industry/all/` reach every role's L0 checklist whatever the project's stacks, and before `project.yaml` exists. Checked on twins only: `TestEveryProjectGetsTheBaseRules`, `TestChecklistPicksActiveStandardsOfTheStacks` and `TestJobWithoutProjectFileGetsTheBaseRules` (Postgres).

On the owner's Mac, on a stable tag that contains C11:

1. Queue a small task on any tenant. The Lead or Builder job's prompt (worker log or the job's events) carries the checklist lines `all.agents-md`, `all.docs`, `all.notes` and `all.quality`, each with a page under `/standards/industry/all/`.
2. A first task on a repository in a language without a stack pack: its pull request adds a formatter, a linter and a test to `verify` and names them in `AGENTS.md`.

Status: pending
