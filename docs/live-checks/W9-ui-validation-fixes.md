# Web UI fixes from the validation of 2026-12-03

- What. Fixes from the user-view validation (`/mnt/project-files/factory-ui-validation-2026-12-03.md`): the landing page lists every tenant, headings and tab titles name the tenant, worker events show their role, Tenants links open the repository.
- Run. After a stable upgrade, open <http://127.0.0.1:3100>. Open `/` and a tenant's Overview with nothing in 24 hours; open one task of `market-brain` and Activity; open Tenants and click each link.
- Expect. `/` lists `nightshift`, `market-brain` and `example-solo` with their 24-hour runs; a quiet tenant's Overview says where the work is; no event says `owner` for a `worker.*` line; each Tenants link opens its repository on GitHub, not a 404; Health shows the worker's last job across all tenants.
- Also after the walkthrough fixes: the header shows the running tag (not `dev`); `/` labels the cost as API prices; an escalated task says why at the top; Activity has no `worker.*` rows; the digest shows no asterisks or door ids; times are 24-hour with a zone.
- Walkthrough. Open every screen on the real instance with real data of every tenant (a browser, desktop and phone width), take a screenshot of each, and for each screen write whether the owner would understand it without help: what the screen says it shows, which tenant, whether any number or label could be misread. A check that numbers match the book is not enough; fixtures missed these defects.
Where: stack
Status: pending
