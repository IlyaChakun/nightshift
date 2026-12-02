# Diagnose and troubleshoot

Read a task's history, watch the obs profile, and fix the worker image, modules, tools and mirrors. Index: [`docs/runbook.md`](../runbook.md).

## Read a task's history

`nightshift status --task 42` prints one task's timeline: every move, every job with its
provider, the model and effort it asked for, the model the harness reported it ran, how long it ran, its tokens and cost, and why it ended when it did not finish
(for example the supervisor's `stopped` reason or the harness error). Times are in the
tenant's `schedule.timezone`. Run it inside the service like the other terminal commands:

```sh
docker compose exec nightshift nightshift status --task 42
```

In Grafana (obs profile) the same lines are the Task timeline dashboard ([Observability](#observability-obs-profile)).

For the raw rows, query the book. Every state change and decision is a row in `book.events`. The table is append-only, so the
history is complete. Columns (`internal/data/book/migrations/00001_book.sql`): `id` (global order),
`tenant`, `task_id` (references `book.tasks.id`; null for events without a task), `kind`
(for example `task.moved`), `actor` (`system`, a role, or a chat, GitHub or tracker id),
`payload` (jsonb), `trace_id` and `created_at`.

```sh
docker compose exec postgres psql -U postgres -d book -c \
  "SELECT id, created_at, kind, actor, payload FROM book.events
   WHERE task_id = 42 ORDER BY id"
```

Replace `42` with the task id (`SELECT id, title, state FROM book.tasks ORDER BY id DESC
LIMIT 10` lists recent tasks). Add `AND kind = 'task.moved'` to see only moves, or
`payload->>'key'` to pick one field out of a payload. For the stable instance use
`scripts/stable.sh compose exec postgres psql ...`. Do not try to edit or delete events: a
trigger rejects it.

## Observability (obs profile)

Start Grafana, Loki, Tempo and Prometheus next to the factory:

```sh
NIGHTSHIFT_OTLP=http://lgtm:4318 NIGHTSHIFT_TELEMETRY=1 docker compose --profile obs up -d
```

Grafana is on `http://127.0.0.1:3000` only: log in as `admin` with the password in
`deploy/secrets/grafana_admin_password` (`sudo cat` on Linux). A task has one trace: the worker exports a span per
job, agent turn and check. Claude Code (2.1.332) sends logs with the same trace id, so Loki
links to the task, but in `-p` mode its spans start their own traces. Codex sends no telemetry.

The Nightshift folder holds the dashboards; Grafana reads them from the book as `grafana_ro`.
**Task timeline**: pick the tenant, type a task id, and see every event and job of the task, as
`nightshift status --task <id>` shows them without payload or result text. `scripts/stable.sh up`
and `deploy/upgrade.sh` run `deploy/init-secrets.sh` to create a missing obs secret; with plain
`docker compose`, run it yourself (on Linux with `sudo`). Dashboards (`deploy/grafana/dashboards/`)
are read-only.

## The worker image (Debian, mise)

The worker is Debian slim with mise, git, make, build-essential, Node (for the agent CLIs) and no
language toolchain (ADR 0009). A project pins its toolchain in `mise.toml` or `.tool-versions`;
before each job the runner runs `mise install` (into the `agent-home` volume, so the second job
installs nothing) and then the project's `setup`. A first job on new versions downloads them through
the install allowlist (see [A project's tools fail to install](#a-projects-tools-fail-to-install)). `MISE_VERSION=<apt version>`
pins mise at build time; empty takes the newest. `/tmp` of the worker is executable, because Go, Node
and Gradle run what they build there.

## Go modules fail to download

The worker fetches Go modules from the `modcache` service (`GOPROXY=http://modcache:3000`), the only
container that reaches `proxy.golang.org` and `storage.googleapis.com` (ADR 0008). If a build says
it cannot download a module, check `docker compose logs modcache` and that the service is up; the cache
lives in the `modcache` volume and can be deleted safely, it refills on demand. Do not add
`storage.googleapis.com` to `deploy/egress-acl.yaml`.

## A project's tools fail to install

When a project pins its tools (`mise.toml`), the worker asks the `toolchain` service to run
`mise install` before the agent starts (ADR 0010). The service is the only container that reaches the
tool hosts, through its own proxy `egress-install` and the allowlist `deploy/egress-install-acl.yaml`
(Go tools built from source come through `modcache`).
If a job fails with "toolchain install failed", the owner's card names the hosts whose downloads
failed ("downloads failed from ..."; the `toolchain` service only, not a worker that runs mise itself); the full output is in `docker compose logs toolchain egress-install`.
A host refused by the proxy is not in that allowlist (Java and Rust hosts are added here, per
instance, with the first such project). A new host is the owner's decision (`docs/decisions.md`); then
add it to `egress-install-acl.yaml`, never to `egress-acl.yaml`, which belongs to the agent. mise
resolves only the worker's own platform (ADR 0030), so a request for a musl, macOS or Windows build
means a project setting asks for it.
Installed tools live in the `agent-home` volume, one directory per tenant (`tenants/<tenant>`), and survive restarts. Two tenants that pin the same tool versions install them twice.

## Copies of repository mirrors

The `repos` volume may hold `<name>.git.broken-<n>` (a mirror damaged on disk) or
`<name>.git.unconverted-<n>` (a mirror that could not be reduced to branches and tags). No job reads
them. They use disk, and an unconverted one still holds the commits of fork pull requests. Delete them
once the log shows the new mirror works, unless you need a branch from them that was never pushed.
