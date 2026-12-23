# Stable instance and upgrades

Run the pinned stable instance next to development, upgrade it and take the emergency path. Index: [`docs/runbook.md`](../runbook.md).

## Stable instance

The factory that works on its own repository runs a tagged release of `main`, as a second
compose project (`nightshift-stable`) with its own volumes, images and config. Building or
breaking the development stack in the checkout does not touch it. Its tenant holds every
change for the owner's Approve on GitHub except `low` risk (documents and test files within
the limits of `.nightshift/blast-radius.yaml`), which merges on green CI:

```yaml
review:
  mode: blast_radius
  actions: { low: auto, medium: review, high: review, critical: review_design_and_pr }
```

```mermaid
flowchart LR
  M[main] --> L[live check on the dev stack] --> T[tag factory-stable-date] --> S[scripts/stable.sh up tag]
  S --> F[stable instance] --> P[pull requests to main]
```

State lives in `~/.nightshift/stable` (`NIGHTSHIFT_STABLE_HOME`):

| Path | What it is |
| --- | --- |
| `config/` | `instance.yaml`, `providers.yaml`, `tenants/<the factory's tenant>/` |
| `env` | `CLAUDE_CODE_VERSION`, `CODEX_VERSION`, `NIGHTSHIFT_OTLP`, `NIGHTSHIFT_TELEMETRY` |
| `releases/<tag>/` | the sources of each tag, written by the script |
| `current`, `previous` | the running tag and the one before it |
| `offsite/` | the off-site copy of the book's dumps |

The secrets are the files of `deploy/secrets/` in the checkout (`NIGHTSHIFT_STABLE_SECRETS`
names another directory); the release links to them, nothing is copied.

### Before you delete or re-clone the checkout

The checkout holds four paths that git does not track and the instance cannot start without:
`deploy/secrets/`, `deploy/config/`, `deploy/.env` and `.env`. The stable release links to
`deploy/secrets/` in the checkout, so removing the folder also stops the stable instance at its
next start. The backup covers the book only, so nothing else keeps a copy of them.

1. Rename the old folder, do not delete it: `mv nightshift nightshift-old`.
2. Clone again and copy the four paths back with their modes and owners (`cp -a`, with `sudo`
   for the files a container uid owns).
3. Start the stable instance, `scripts/stable.sh up "$(cat ~/.nightshift/stable/current)"`, and
   remove `nightshift-old` only after its doctor passes.

If the old folder is already gone, look in the Trash first; without it every secret is issued
again ([secrets](../secrets.md), [Rotate secrets](backup-and-secrets.md#rotate-secrets)).

### First install

1. Set up and check one instance with [`setup.md`](../setup.md), so the secrets, the GitHub App
   (installed on the factory's repository) and the chat app exist. It needs two tenants: one
   named `nightshift` for the factory's repository, and a sandbox one on the `inbox` adapter
   that stays on the development stack.
2. Stop the development stack: `(cd deploy && docker compose --profile obs stop)`.
3. Move the factory's tenant to the stable instance, so only one instance serves it:

   ```sh
   S=~/.nightshift/stable && mkdir -p $S/config/tenants
   cp deploy/config/instance.yaml deploy/config/providers.yaml $S/config/
   mv deploy/config/tenants/nightshift $S/config/tenants/
   cp deploy/.env $S/env
   ```

4. Tag a commit of `main` that passed the live check, and start it:

   ```sh
   git tag -a factory-stable-$(date +%F) <commit> -m "stable factory" && git push origin factory-stable-$(date +%F)
   scripts/stable.sh up factory-stable-$(date +%F)
   ```

5. On a new book, once: start task numbers away from the other instance, because a task's
   branch is `ns/<number>`.

   ```sh
   scripts/stable.sh compose exec -T postgres psql -U postgres -d book -c \
     "ALTER TABLE book.tasks ALTER COLUMN id RESTART WITH 1000"
   ```

### Day to day

`scripts/stable.sh compose <args>` is `docker compose` on the running release:

```sh
scripts/stable.sh current
scripts/stable.sh compose exec nightshift nightshift task add nightshift "docs: ..."
scripts/stable.sh compose logs --tail 100 nightshift worker
scripts/stable.sh compose stop        # start again with: scripts/stable.sh compose start
```

The stable instance runs `restart: always`: it comes back when Docker Desktop starts again, after
a `stop` too. To keep it off across a Docker restart, use `scripts/stable.sh compose down` (the
book stays in its volume); `scripts/stable.sh up <tag>` starts it again.

Never run plain `docker compose` inside a release directory: without the project name it
would replace the development stack.

### Both instances on one machine

- Only the stable config names the chat adapter and the factory's repository. The development
  config keeps sandbox tenants on the `inbox` adapter: two instances on one chat app would
  each receive part of the events.
- A subscription provider (`claude-sub`) allows one session at a time across both.
  `scripts/stable.sh` and `deploy/upgrade.sh` add `deploy/docker-compose.sublease.yml`, which
  mounts the volume `nightshift-sublease` (they create it) into the worker; a subscription job
  holds a lock there while its agent runs, so the stacks take turns per job (ADR 0036). A job
  that waited logs "waited for the subscription lock". A stack started without that file, or a
  release from before it, takes no lock: stop the stable worker
  (`scripts/stable.sh compose stop worker`) while such a stack runs a task.
- Grafana of both uses port 3000: start the development stack without `--profile obs`.
- The secret files are shared, the books are not. After rotating a Postgres role password
  ([Rotate secrets](backup-and-secrets.md#rotate-secrets)), run the same `ALTER ROLE` with
  `scripts/stable.sh compose exec postgres ...`; after any rotation restart the stable
  services that read the secret.
- The default off-site copy is a local directory, one per instance. With a remote
  `restic_repository`, give the stable instance its own secrets directory and repository:
  in one repository the two books' snapshots prune each other.

### Upgrade

Move to a new tag only after a green live check of that commit. One command does both:

```bash
deploy/upgrade.sh --check-only     # check origin/main, change nothing
deploy/upgrade.sh                  # check origin/main, then tag it and upgrade
```

A change only under `ui/` and `deploy/ui/` ships alone: `deploy/upgrade.sh --ui-only [commit]` checks CI, refuses a commit that changes anything else against the running tag, runs `scripts/ui-image-check.sh`, tags the commit, restarts only the `ui` service (`scripts/stable.sh ui <tag>`) and checks that <http://127.0.0.1:3100> answers, or starts the UI before it again. The core and the worker keep running; the tag of the UI is in `~/.nightshift/stable/ui`. A full upgrade restarts a running UI from its own tag, and recreates a running `tunnel` from the new release, so a new ngrok image reaches it; a stopped tunnel stays off. A tunnel that does not start is named with its retry command: `scripts/stable.sh compose --profile tunnel up -d --no-deps tunnel`.

Run it from a checkout at or after the commit it installs (`git checkout main && git pull --ff-only`): this script and `scripts/stable.sh` run from the checkout, and it refuses an older one. It takes an optional `main` commit. In order it: waits for `ci-ok` (it stops when a newer push cancelled every `verify` run: name a newer commit); runs the [drill](backup-and-secrets.md#drill-do-the-backups-and-the-isolation-really-work); leaves the stable worker working when it mounts the subscription lock and the commit has `deploy/docker-compose.sublease.yml`, else stops it once idle; builds the development stack from the commit (this checkout's `.env`, secrets and a copy of `deploy/config` whose check tenant releases in quiet hours); cancels the sandbox and journey tasks earlier checks left open (not one in `ready` or `merging`), and names every other open task of its book, whose log lines the log step leaves out; runs both doctors, installs the pinned tools from an empty directory, downloads a module through `modcache`, takes a new one of `example-solo` (`NIGHTSHIFT_CHECK_TENANT`) to `released`, runs the [journeys](#journeys), runs the off-site copy and the restore test, reads the logs, stops the development stack, and only if all passed tags `factory-stable-<date>[.N]`, pushes the tag and runs `scripts/stable.sh up`.

The switch does not cut off a running job: `scripts/stable.sh up` drains the old release's worker after the build (`SIGUSR1`; it finishes its job, claims no other and logs `worker drained`), waits up to `NIGHTSHIFT_DRAIN_SECONDS` (default 3600), stops it, then starts the new release ([ADR 0036](../adr/0036-upgrade-without-pausing-tenant-work.md)). A release from before the drain gets no signal; its job is cut off and retried when its lease ends. To drain by hand: `scripts/stable.sh compose kill -s SIGUSR1 worker`, then `scripts/stable.sh compose logs worker | grep "worker drained"`; `scripts/stable.sh compose restart worker` makes it take jobs again.

If startup fails, a service fails while settling, release logs show errors or state cannot be read, the upgrade restarts the previous tag, checks the running core and worker against it and still exits unsuccessfully. If recovery cannot be confirmed or the upgrade was interrupted after activation, run the printed `scripts/stable.sh up <previous-tag>`. The candidate tag stays in Git.

After a successful upgrade the CLI state older releases kept in `/home/agent` (`.claude`, `.claude.json`, `.codex`) moves to root-only `/home/agent/.pre-tenant-state/<time>` (`deploy/legacy-home.sh`); nothing is deleted, remove it when no longer needed. The development stack's volumes stay after `down`; restart it with `docker compose up -d`.

It needs `docker`, `gh` signed in for this repository, and a development stack that serves a
sandbox tenant. The annotated tag carries your git committer email: with GitHub's email privacy
on, set `GIT_COMMITTER_EMAIL` to your `noreply` address. Book migrations only add, so an older
release reads a newer book.

### Journeys

`nightshift eval journeys --tenant example-solo --tag <tag>` runs three typical tasks one after another on the development stack, as the owner would, with real models: `large-doc` (a ~250 KB ledger file, then on every later run a line inserted before its final blank line), `owner-question` (an owner question after Lead's first reply, sent as the note of an Edit when the spec already waits) and `spec-edit` (Edit on the first spec, then Approve). Every idea ends with "Merge: factory", the run answers each Lead question with that choice too, and a spec that still holds the pull request for the owner goes back to Lead once with the same choice before the run approves it (Lead recommends the owner's review for docs-only work).

The upgrade's tag is the short commit and the run's time (`<commit>-<MMDDhhmmss>`, UTC), so a rerun on the same commit asks for a new change, and Lead does not cancel it as a duplicate. Each task must reach `released`. It is judged by `internal/observability/journey`: a pull request within 45 minutes of approval, no 15 minutes idle in a slot state with no job open, no repeated failure or more than 6 Builder jobs, a Lead reply within 10 minutes of each owner message, and the pull request named in the thread ("Builder opened pull request #N"). An escalated task, one waiting in `human_review`, a finding that cannot heal or 45 minutes from the idea without `released` ends the journey and cancels its task; any finding fails the upgrade before the tag, and the output names the task and the rule. Read a task with `nightshift status --task <n>` on the development stack.

They spend model tokens (an estimate: three small tasks), so only the upgrade runs them, never a pull request. The stable worker keeps working while they run; their jobs and the stable instance's take turns on the subscription, and the journey checks, their timeout and the sandbox task's leave a job's wait for the lock out of their time bounds. Against a release from before the lock the stable worker rests instead, for up to about 2.5 hours (an estimate: three journeys at their 45-minute bound plus waits). Ctrl-C or a TERM during the journeys stops them at once; the upgrade then stops the development stack, wakes the stable worker and tags nothing. To run them alone on a running development stack:

```sh
(cd deploy && docker compose exec -T nightshift nightshift eval journeys --tenant example-solo --tag manual)
```

## Upgrade the factory

The factory's own instance is upgraded with `deploy/upgrade.sh`, see
[Stable instance](#stable-instance). Phase 6 adds the fast polygon to its checks.

## Emergency path

If a broken version cannot fix itself, use an interactive Claude Code session
outside the factory on a fresh branch and a normal PR.
