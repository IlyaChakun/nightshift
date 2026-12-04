# U1. Upgrade Postgres to a new major version

State: proposed

Source: Dependabot PR #541 (2026-12-01) bumps only the `backup` container to `postgres:19.0-alpine` while the server stays on `pgvector/pgvector:pg18`; left open on purpose (comment on #541, 2026-12-02).

Why it needs a plan: a new major version cannot open the old `pgdata` volume, and dumps from a newer `pg_dump` are not guaranteed to restore on an older server. The client and the server move together.

What to do: wait for a `pgvector` image of the new version; one PR bumps `postgres` and `backup` together; `deploy/upgrade.sh` takes a fresh dump, starts the new server on a new volume, restores, runs the restore test and keeps the old volume for rollback; Dependabot ignores major versions of `postgres` in `.github/dependabot.yml` until then.

Check: a T6 test that upgrades a compose stack with data from 18 to 19 and rolls back; live on the Mac at the next upgrade, with the backup and restore test green afterwards.
