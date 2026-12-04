# Each release is recorded as a deployment of its environment

Plan: `docs/plan/environments/README.md`, item E2b; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac.

1. Upgrade the stable instance to a release with migration `00027_deployments.sql`, with a tenant whose project releases with `compose-local`.
2. Merge one task of that tenant and wait for its release.
3. Run `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT tenant, environment, revision, previous, decision, result FROM book.deployments ORDER BY id DESC LIMIT 3"`.

Expect: the migration applies on the live book without an error; one row for the merge commit with `environment` empty (the single release target), `decision` `auto`, `result` `released` and `previous` the revision before. Not proven on fakes: the migration on the live book's existing `deploy_steps` rows and the real release path.

Where: stack
Result so far: none

Status: pending
