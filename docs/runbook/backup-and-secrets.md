# Backups and secrets

Back up and restore the book, drill the backups and the isolation, and rotate secrets. Index: [`docs/runbook.md`](../runbook.md).

## Back up and restore the book

- `backup` dumps the book every hour to the `dumps` volume and keeps 48 dumps.
- `offsite` copies the dumps every night with restic to `restic_repository`
  (default `deploy/offsite/`, mount a second disk there or point it at cloud storage).
- Every Sunday `backup` restores the newest dump into a scratch database and writes the
  time to `/dumps/restore-test.ok`. Check it: `docker compose logs backup | grep restore`.

The restore test builds its scratch database from `template1`, which carries the `vector` extension
on instances created after 2026-11-25. On an older data directory add it once, as the superuser:
`docker compose exec postgres psql -U postgres -d template1 -c 'CREATE EXTENSION IF NOT EXISTS vector'`;
until then the weekly test fails with "permission denied to create extension".

Restore:

1. `docker compose stop nightshift`.
2. Pick a dump: `docker compose exec backup ls -t /dumps`. If the machine was lost, run
   `sudo deploy/init-secrets.sh`, put the saved password into `restic_password`, start
   `postgres` and `backup`, then fetch the dumps from the off-site copy:

   ```sh
   docker compose run --rm --entrypoint sh offsite -c \
     '. /etc/backup/env.sh && restic restore latest --target /offsite/restore'
   docker compose cp offsite/restore/dumps/<file> backup:/dumps/
   ```

3. Restore as the superuser inside `postgres`; the `backup` container only holds the
   read-only `book_backup` role. With the chosen file:

   ```sh
   docker compose cp backup:/dumps/<file> /tmp/book.dump
   docker compose cp /tmp/book.dump postgres:/tmp/book.dump
   docker compose exec postgres sh -c 'dropdb -U postgres --force book &&
     pg_restore -U postgres --create --exit-on-error -d postgres /tmp/book.dump && rm /tmp/book.dump'
   rm /tmp/book.dump
   ```

4. `docker compose start nightshift` and check that it is healthy and old threads still
   get "Noted on task" replies.

## Drill: do the backups and the isolation really work

`make drill` (or `scripts/drill.sh`) needs Docker and about ten minutes the first time, when it builds
the worker image. It starts a throwaway compose project named `nightshift-drill` with its own volumes
and without the `nightshift` service, so it never touches your stack or connects to chat or GitHub.
It prints one line per check and ends with `N checks, M failed`:

- Phase 1: Postgres starts and migrates; a marker row is dumped by `backup`, the weekly restore test
  passes, the book is dropped and restored by the steps above, and the marker is still there; state
  survives a restart of Postgres.
- Phase 2: as the agent user in a worker container there is no GitHub, chat or tracker token, the
  worker's secrets are unreadable (and mounted, read as root), an allowlisted host answers through the
  proxy, and a host outside the allowlist, a private address, a direct connection and Postgres are all
  refused. Each "refused" check has a control that proves the tool works, so a broken container cannot pass.

CI runs it too (job `stack` of `verify.yml`) when `deploy/`, the Dockerfile, the runner or the drill change. Run it locally after such changes, and note the date and result in
`docs/status.md`. `--keep` leaves the project running for a look; remove it with
`docker compose -p nightshift-drill -f deploy/docker-compose.yml down -v`.

## Rotate secrets

Every 3 months and at once on suspicion. The general order: create the new secret,
update `deploy/secrets/`, restart the service that reads it, revoke the old one.
Keep each file 0400 and owned by the uid of its reader (see `deploy/init-secrets.sh`).

- **Remote MCP token.** Overwrite the tenant's `tenants/<name>/mcp_token` (or `mcp_token`) with a new random value (`openssl rand -hex 32`),
  restart `nightshift`, and give the new token to the connector.
- **Chat tokens.** Regenerate them in the chat app settings, overwrite
  `chat_bot_token` and `chat_app_token`, then `docker compose restart nightshift`.
- **Postgres role passwords.** `deploy/postgres/10-roles.sh` runs only on an empty
  data directory, so a new password must be set in the database too. Each password is
  stored twice: in `pg_<role>_password` (read by `postgres`) and inside the URL in
  `pg_<role>` (read by `migrate` or `nightshift`). For the `nightshift` role:

  ```sh
  pw=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
  docker compose exec postgres psql -U postgres -d book \
    -c "ALTER ROLE nightshift PASSWORD '$pw'"
  sudo sh -c "printf '%s' '$pw' > deploy/secrets/pg_nightshift_password"
  sudo sh -c "printf '%s' 'postgres://nightshift:$pw@postgres:5432/book?sslmode=disable' \
    > deploy/secrets/pg_nightshift"
  docker compose restart nightshift
  ```

  For `book_owner` use `pg_owner_password` and `pg_owner`; nothing needs a restart,
  because only the next `migrate` run reads it.
- **Backup role.** `ALTER ROLE book_backup PASSWORD ...`, overwrite
  `pg_backup_password`, then `docker compose restart backup`.
- **Superuser password (`pg_admin`).** `ALTER ROLE postgres PASSWORD ...` and overwrite
  `pg_admin`; only `postgres` reads it.
- **Restic password.** Add a key, switch the file, then remove the old key; the
  repository is not re-encrypted. `restic key add` asks for the new password:

  ```sh
  docker compose run --rm -it --entrypoint sh offsite -c \
    '. /etc/backup/env.sh && restic key add && restic key list'
  ```

  Put the new password into `restic_password` and the password manager, then run
  `restic key remove <old id>` the same way.
- **Phase 2 and later:** harness credentials, worker token, tracker and GitHub App
  tokens follow the general order.
