# C10 — the "how we work" interview reaches every role

Plan item: C10 in [`docs/plan/tenants/README.md`](../plan/tenants/README.md). The `onboard-tenant` skill asks how the owner wants the work done (`templates/how-we-work.md`), `tenant init` puts the answers into the onboarding pull request as `docs/how-we-work.md`, and the conductor gives that file to Lead, Builder and Verifier once it is in the repository. Checked on twins only: the `onboard` package tests, `TestOnboardANewTenantEndToEnd` and `TestBuilderGetsHowWeWork` (Postgres).

On the owner's Mac:

1. A new tenant: run the `onboard-tenant` skill. It asks one question per section of the template, each with a default; `tenant init <name> --repo-dir <checkout>` refuses the draft while an `(ask)` is left, and exits 0 once all are answered.
2. The onboarding pull request holds `docs/how-we-work.md` and the `AGENTS.md` draft links it.
3. An onboarded tenant without the file: `nightshift tenant doctor <name> --repo-dir <checkout>` shows `warn  ready: how we work`. Add the file by a factory task; after it merges, the next Lead job's prompt carries a `## docs/how-we-work.md` part (the job's events or the worker log).

Status: pending
