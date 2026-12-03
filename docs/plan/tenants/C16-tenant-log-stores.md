# C16. Tenants connect their own log stores

State: proposed

Source: owner, 2026-12-03 18:07 UTC, when he allowed the GitHub log storage host for J16: logs always matter, and later a tenant should connect its own log store (Splunk and similar) to the factory, to see logs while debugging and the logs of production.

What to do: a `logs` contract in `internal/control` (search by service, time window and text; read-only), one adapter per store under `internal/adapters/logs/` with a twin, and a tenant setting that names the store and its credential file. Builder and Verifier get bounded, masked excerpts through `nightshift` (the worker never holds the credential); the owner reads them through the door. No store is built into the core; the first adapter is the first tenant's store.

Needs the owner: each store's host is a new egress host for `nightshift`, and its credential is a new secret; the data class of production logs (personal data in logs) decides what may reach a model.

Check: T1 on the adapter's twin, a T4 scenario where a red check's finding carries a store excerpt; a live check on a tenant's real store.
