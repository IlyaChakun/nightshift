# C10 — the "how we work" interview reaches every role

Plan item: C10 in [`docs/plan/tenants/README.md`](../plan/tenants/README.md). The `onboard-tenant` skill asks how the owner wants the work done (`templates/how-we-work.md`), `tenant init` puts the answers into the onboarding pull request as `docs/how-we-work.md`, and `project.yaml: instructions` lists it, so Lead, Builder and Verifier read it. Checked on twins only: the `onboard` package tests and `TestOnboardANewTenantEndToEnd`.

On the owner's Mac:

1. A new tenant: run the `onboard-tenant` skill. It asks one question per section of the template, each with a default; `tenant init <name> --repo-dir <checkout>` refuses the draft while an `(ask)` is left, and exits 0 once all are answered.
2. The onboarding pull request holds `docs/how-we-work.md` and the `AGENTS.md` draft links it.
3. An onboarded tenant without the file: `nightshift tenant doctor <name> --repo-dir <checkout>` shows `warn  ready: how we work`. Add the file and its `instructions` line by a factory task; after it merges, the next Lead job's prompt carries a `## docs/how-we-work.md` part (the job's events or the worker log).
4. C11: the same Lead or Builder job's prompt carries the checklist lines `all.agents-md`, `all.docs`, `all.notes` and `all.quality`; a first task on a repository in a language without a stack pack adds a formatter, a linter and a test to `verify` and names them in `AGENTS.md`.

Status: pending
