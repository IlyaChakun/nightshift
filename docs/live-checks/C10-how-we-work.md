# C10 — the "how we work" interview reaches every role

Plan item: C10 in [`docs/plan/tenants/README.md`](../plan/tenants/README.md). The `onboard-tenant` skill asks how the owner wants the work done (`templates/how-we-work.md`), `tenant init` puts the answers into the onboarding pull request as `docs/how-we-work.md`, and `project.yaml: instructions` lists it, so Lead, Builder and Verifier read it. Checked on twins only: the `onboard` package tests and `TestOnboardANewTenantEndToEnd`.

On the owner's Mac:

1. A new tenant: run the `onboard-tenant` skill. It asks one question per section of the template, each with a default; `tenant init <name> --repo-dir <checkout>` refuses the draft while an `(ask)` is left, and exits 0 once all are answered.
2. The onboarding pull request holds `docs/how-we-work.md` and the `AGENTS.md` draft links it.
3. An onboarded tenant without the file: `nightshift tenant doctor <name> --repo-dir <checkout>` shows `warn  ready: how we work`. Add the file and its `instructions` line by a factory task; after it merges, the next Lead job's prompt carries a `## docs/how-we-work.md` part (the job's events or the worker log).

Run on tag .5: Step 3 partial 2026-11-29 on `factory-stable-2026-11-29.5` (7acf2e5), by the Mac thread's account, raw results `~/nightshift-evals/2026-11-29/live-checks-29.5.txt` (not read from here): `tenant doctor` warns "how we work: missing", expected until the tenant's file lands. Not run: steps 1 and 2.

Where: model
Status: pending
