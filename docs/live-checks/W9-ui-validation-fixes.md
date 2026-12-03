# Web UI fixes from the validation of 2026-12-03

- What. Fixes from the user-view validation (`/mnt/project-files/factory-ui-validation-2026-12-03.md`): the landing page lists every tenant, headings and tab titles name the tenant, worker events show their role, Tenants links open the repository.
- Run. After a stable upgrade, open <http://127.0.0.1:3100>. Open `/` and a tenant's Overview with nothing in 24 hours; open one task of `market-brain` and Activity; open Tenants and click each link.
- Expect. `/` lists `nightshift`, `market-brain` and `example-solo` with their 24-hour runs; a quiet tenant's Overview says where the work is; no event says `owner` for a `worker.*` line; each Tenants link opens its repository on GitHub, not a 404; Health shows the worker's last job across all tenants.
Where: stack
Status: pending
