# U2. Move the book to pgvector 1.0 and a new Debian

State: proposed

Source: Dependabot PR #697 (2026-12-22) offered a new digest of the tag `pg18`. By the image configs, it moves pgvector 0.8.7 to 1.0.0 and Debian bookworm to trixie; Postgres stays on 18.7. Not taken; the image is pinned as `0.8.7-pg18-bookworm` instead.

Why it needs a plan: CI starts every stack on an empty volume, so it stays green while an existing `pgdata` volume is at risk (read from the code and the Postgres sources, not reproduced):

- a new Debian brings a new glibc, which can sort text differently, so text indexes need a `REINDEX` and each database `ALTER DATABASE ... REFRESH COLLATION VERSION`;
- until `template1` is refreshed, `createdb` in `deploy/backup/restore-test.sh` fails, and the upgrade runs that test;
- existing databases keep the old extension until a superuser runs `ALTER EXTENSION vector UPDATE` in `book` and `template1`.

When: before the next Postgres 18 minor release is needed. Images of an older pgvector version do not seem to be rebuilt (`0.8.6-pg18-bookworm` still holds Postgres 18.6, read 2026-12-22), so later Postgres and Debian fixes probably arrive only in 1.x images. Dependabot offers 1.x in its own pull request; hold it until this item is done.

What to do: first pgvector 1.0.0 on bookworm with the extension step in the upgrade; the new Debian separately, together with [U1](U1-postgres-major-upgrade.md), whose dump and restore into a new volume rebuilds every index.

Check: a T6 test that opens a volume with data made by the old image, upgrades it, and runs the backup and restore test; then live on the Mac.
