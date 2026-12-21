# Run an instance

Start, stop and operate one instance: the conductor, chat without Slack, the remote door and the doctor. Index: [`docs/runbook.md`](../runbook.md).

## Start and stop

1. Once: `sudo deploy/init-secrets.sh` (macOS with Docker Desktop: without `sudo`, here and in
   the `chown` steps, which you skip). It writes random Postgres passwords, the worker token (and its hash) and the restic
   password to `deploy/secrets/`, each file 0400 and owned by the reading container's uid.
   Save `restic_password` in the password manager. Every file, who creates it and who
   reads it: [`docs/secrets.md`](../secrets.md).
   A data directory created before `book_backup` existed needs the role once, by hand:
   `CREATE ROLE book_backup LOGIN CREATEDB PASSWORD '<pg_backup_password>' IN ROLE pg_read_all_data;`
   and `GRANT CONNECT ON DATABASE book TO book_backup;` as `postgres`.
2. Follow [setup sections 1–3](../setup.md) to prepare the mounted files and your chosen chat
   adapter. Slack uses two tokens. The terminal inbox works with empty chat files.
3. Put `instance.yaml`, `providers.yaml` and `tenants/` into `deploy/config/` (or set
   `NIGHTSHIFT_CONFIG`). The instance talks to github.com unless `instance.yaml` has a
   `code_host` block (`api_url`, `git_url`); `https` is required, except for a single-label host
   such as a compose service name. Only the CI stack sets it (ADR 0033).
4. `cd deploy && docker compose up -d --build`. The one-shot `migrate` runs first;
   `docker compose ps` shows `nightshift` as healthy.

Stop with `docker compose stop` (state stays in the `pgdata` volume) or `down`. Never
`down -v`: it deletes the book and the dumps. Services restart `unless-stopped`, and Docker
Desktop's quit counts as a stop, so after Docker starts again run `docker compose up -d`, or set
`NIGHTSHIFT_RESTART=always` in `deploy/.env` to have them come back. The stable instance does
that by itself ([stable.md](stable.md)).

## The conductor

`nightshift serve` runs the conductor (queued task → Builder → pull request → merge). Compose passes `--repos /repos`; the conductor stays off until it has a GitHub credential. The repository needs a CI check on pull requests: the conductor waits until one reports. When none reports within 30 minutes, or the code host refuses to start the runs for the account (billing, a spending limit), you get one card with that cause; the task waits in checks, with no Builder round, and goes on once CI reports after your fix.

### GitHub credential

Use a GitHub App, so you can approve its pull requests. `docs/setup.md` section 5 creates it with one command. By hand:

1. Register an app (GitHub > Settings > Developer settings > GitHub Apps): webhook off, only on your account; repository permissions Contents, Pull requests and Commit statuses read and write, Checks, Actions and Code scanning alerts read. Never Workflows.
2. Install it on the tenant's repositories only.
3. Write the App ID to `deploy/secrets/github_app_id` and the private key to `deploy/secrets/github_app_key`, both 0400 (Linux: owner 10001; `chmod 0600` existing empty files first).
4. `docker compose up -d --force-recreate nightshift`.

A fine-grained token in `deploy/secrets/github_token` (same permissions) also works, but you cannot approve its pull requests, and CI comes only from Actions runs and commit statuses (it cannot read check runs).

### Queue, cancel and schedule tasks

The conductor checks for work every 15 seconds; a chat idea goes through Lead and spec approval; a tenant without a Lead provider gets a card that says so, and the task is canceled.

| Do | Command |
|---|---|
| Queue work for Builder directly | `nightshift task add <tenant> "<what to do>"` in the `nightshift` service |
| Start no earlier than a time | `--not-before 2026-11-26T22:00:00+01:00` |
| Order | `--priority N` (-10 to 10, higher first); for a Lead spec, check the schedule on the spec card |
| End a task nothing watches | `nightshift cancel [--tenant name] <task>` (a released task can only be rolled back) |

A pull request merged or closed on GitHub while its task has one moves the task to `merged_by_team` or `canceled` on the next tick, stops its jobs, tells you in the thread and starts a task that depends on it.

### Memory, search and tracker

- `nightshift memory remember <tenant> "<fact>"` adds a memory-page entry, `nightshift memory show <tenant>` lists the page (at most 40 one-line entries and 4 KB, 90-day expiry; a full page is refused until you merge or drop an entry). Expired and repeated entries are dropped daily (`memory.written` events). Lead's `memory[]` proposals are kept only when they quote an owner message of the task or name a repository file (`memory.accepted`, `memory.refused`).
- `nightshift search <tenant> "<words>"` searches the book (`--kind`, `--limit`).
- In Slack the owner or an approver can use `/ns status` (24-hour summary), `/ns memory`, `/ns remember <fact>` and `/ns search <words>`; anyone else gets no answer.
- A tenant with a built `tracker` adapter (only the twin `fake` so far) gets one issue per task, updated as it moves; a cancel or a P0–P3 priority set there by the owner or an approver comes back. Another adapter name runs without a projection, and the log says so.

### Morning digest

`nightshift digest <tenant> [--since 24h] [--send]` prints the digest, at most 3,000 characters. The head (window, what waits for you, the state of `main`, merges and by whom, the factory's own tasks), "Needs you", "Merged" (at most 8 pull requests, protected paths and unreviewed code first, each with its URL and Revert button) and the conclusion always show; "What changed", "Plan" (up to six open parts of `docs/plan/`), "Decisions" (at most 5) and health detail show while they fit. A merge list that cannot be read is said so at the top, never shown empty. `/ns status` shows its own head and the same "Needs you".

With the `slack-app` or `inbox` adapter and `people.owner.chat` set, the digest goes to the owner once a local day after `schedule.morning_summary` (default 09:00, in `schedule.timezone`); if merges cannot be listed it retries every 10 minutes and after two hours sends it marked incomplete. `--send` queues an extra copy under its own key (refused while the list is incomplete); a running `nightshift serve` delivers it. Slack sends it as a direct message; on `inbox` it shows in the web Chat screen under "From Nightshift" and in the remote door's `digest` tool. Pull requests labeled `parked` or `on-hold` are not listed as idle, only counted. The welcome note goes to `slack-app` tenants only.

### Quiet hours and review waits

- `schedule.quiet_hours: "22:00-09:00"` (may cross midnight; unset means none): `decision_needed` and `ready_for_acceptance` cards and a merge followed by a production release wait for the window's end, unless `schedule.releases_in_quiet_hours: true`. Answers, blockers and the digest go at once; a repository without a release target merges at any hour. A task stuck in `merging`: check the conductor log for a capability or window read error, the project file on the base branch, the release adapter and recipe, `serve -deployer-url` and the schedule; the next tick retries.
- `review.remind_after_hours: [4, 24]` sends one reminder card per wait (held in quiet hours) to the task's thread, else to `people.owner.chat`; with neither the log says "review reminder not sent" and the timeline gets `review.reminder_unsent`.
- `review.planned_autostart: true` (off unless set, never for `governance: team`) starts a spec Lead wrote from complete plan cards (`plan.cards`, [projects](projects.md)) without your Approve click, when the plan files are in `protected` in `project.yaml` and the card shows no warning; the spec card says so, and merge still follows `review.mode`.
- `review.sla_automerge_hours: 12` (off unless set, never for `governance: team`) approves a `low` pull request nobody reviewed in that time, with a passing Verifier review of the current head, an eligible release window and an unchanged blast radius; the owner gets a notice. `verifier_unavailable` in the history means it waits for an authorized GitHub review. Every tenant needs `providers.verifier`: without one tasks stop there, and `deploy/upgrade.sh` refuses to start.
- `review_required` after resuming an open pull request: an authorized reviewer approves or requests changes on the recorded revision. If recovery reports no completed train rebase for the host head, keep the task paused and its PR and train logs for [head reconciliation](../plan/mvp-followups/A01r-resume-evidence.md).

### Model limits

At a provider's limit the task waits for the reset (no reset time: 15 minutes, doubling to 6 hours). A reset later than `on_limit.max_wait` (default `2h`) uses a `tier: fallback` provider from `providers.yaml`, only for a task queued with `--allow-fallback` (`on_limit.fallback: always` or `never` override). Lead never uses a fallback.

### Volumes from an earlier image

`repos` and `artifacts` volumes keep their old owners. Fix them once:

```sh
docker compose run --rm --no-deps --user 0 --cap-add CHOWN --cap-add FOWNER --entrypoint sh nightshift \
  -c 'chown -R 10001 /repos'
docker compose run --rm --no-deps --user 0 --cap-add CHOWN --cap-add FOWNER --cap-add FSETID -v deploy_artifacts:/a \
  --entrypoint sh nightshift -c 'chown 0:10001 /a && chmod 2751 /a'
```

## Answer without Slack

A tenant with `chat: { adapter: inbox }` keeps Lead's cards in the book. Read and answer them with
`docker compose exec nightshift nightshift inbox`, `reply <task> "text"`, `approve <task>` and
`status`, or from your own Claude: `claude mcp add nightshift -- docker compose exec -T nightshift
nightshift mcp`. Every decision records its door (`cli`, `mcp`, `mcp-remote`) as the event's
actor. The remote door for a claude.ai project stays off until the tenant sets
`mcp: { remote: { listen: 127.0.0.1:8765 } }`; see the next section.

## Remote door through ngrok

A claude.ai project or Codex controls a tenant through the remote door: status, new tasks, Lead's
questions and spec approval. Merge to prod, rollback and settings stay in Slack or the terminal. On
your Mac the door is reached through ngrok (decision 17, `docs/research/remote-door-tunnel.md`); a
deployed instance has its own URL and skips steps 1 and 3.

1. Create a free ngrok account. Paste its authtoken into `deploy/secrets/ngrok_authtoken`
   (`init-secrets.sh` made it empty, 0400) and note the free dev domain (`<name>.ngrok-free.app`).
2. Turn the door on in each tenant's `tenant.yaml`; tenants on the same port share one tunnel:

   ```yaml
   mcp: { remote: { listen: 127.0.0.1:8765 } }
   ```

   Each tenant needs its own token, which picks the tenant: `openssl rand -hex 32` into
   `deploy/secrets/tenants/<name>/mcp_token` (owner 10001, 0400). Only when one tenant opens the door
   may it use `deploy/secrets/mcp_token` instead. Restart `nightshift`. A tenant whose token is missing,
   unreadable or shared keeps its door shut; the log says why ("remote mcp door stays shut").
3. Put `NIGHTSHIFT_TUNNEL_URL=https://<name>.ngrok-free.app` (your static dev domain, not a secret) in
   `deploy/.env`, so the URL and the connector stay the same across restarts; on the stable instance it goes in
   `~/.nightshift/stable/env`. Start the agent: in `deploy/`, `docker compose --profile tunnel up -d tunnel`
   (stable: `scripts/stable.sh compose --profile tunnel up -d tunnel`).
   The agent reaches the door on the internal `door` network as `nightshift-door:8765`; nightshift binds
   the door there, not on loopback. If the tunnel log shows a refused connection after a restart of
   `nightshift`, run this step again. "already online from another ngrok agent" means another agent
   of your ngrok account holds the domain (another project or machine): stop it or use another
   account; the tunnel retries, backing off to once an hour. Do not enable ngrok OAuth; the bearer token is the login.
4. Add one connector per tenant in claude.ai or Codex: [`connectors.md`](connectors.md).
5. Ask the connector for `status`. It also offers `inbox`, `task_add`, `reply`, `approve`, `edit`, `reject`, `continue`, `revisit`, `cancel`, and the read tools
   `task_timeline`, `recent` (tasks changed in the last days), `digest` (the last delivered morning digest), `counters` (last 24 hours),
   `search` (earlier work by words) and `memory` (the project memory page). Every call of `search` and `memory`, and every
   decision made this way, records the actor `mcp-remote`. Turn tools off for a tenant with `mcp: { tools_off: [search, memory] }`.

Stop it with `docker compose stop tunnel`; rotate a token as in [Rotate secrets](backup-and-secrets.md#rotate-secrets). The free plan allows 1 GB and 20,000
requests a month.

## Check the setup with doctor

Each container holds only its own secrets, so run the check inside the one you want to test:
`docker compose exec nightshift nightshift doctor` for the service and
`docker compose exec worker nightshift doctor --worker` for the worker.

- Service: `config`, `book`, `code host credential`, and for each tenant its builder provider,
  its chat and each of its repositories.
- Worker: `agent CLIs`, `model credentials` and `egress proxy`.

```text
ok    book: migrated, 0 task(s)
fail  example-solo chat: the owner's chat id or the channels are missing
      fix: docs/setup.md section 3: tokens, the owner's member id and channel ids
2 checks, 1 failed
```

Each line starts with `ok` or `fail`. A `fail` line is followed by a `fix:` line that names the
doc section to read. The last line is `N checks, M failed`. The exit code is non-zero when any
check fails. For a single project use `nightshift tenant doctor` (see Connect a project).

## The web UI

A view of the factory in a browser: tenants, tasks with their flow, activity, decisions, spend, health, memory, rules, agents and tools ([ADR 0034](../adr/0034-read-only-web-ui.md), [ADR 0035](../adr/0035-read-ui-technical-decisions.md)), and a Chat screen where you give Lead a task and reply to it ([ADR 0039](../adr/0039-web-chat-door.md)). Every screen but Chat only reads.

1. `sudo deploy/init-secrets.sh` (an upgrade does it) adds `ui_token`, `pg_readapi_password` and `readapi_url`. The next start of `migrate` gives the SELECT-only role `readapi_ro` its login.
2. Start it: in `deploy/`, `docker compose --profile ui up -d ui` (stable: `scripts/stable.sh ui "$(scripts/stable.sh current)"`), then open <http://127.0.0.1:3100>. The port is open on this machine only.
3. If the page shows an error, `docker compose logs nightshift | grep "read API"` says why the API stayed shut (a missing secret, no login yet for the role). `docker compose logs ui` shows the proxy.

The proxy adds the token to `/api/` requests and forwards only `GET` and `HEAD` there, and `POST` only to the chat door under `/door/`; the browser never holds the read API's token.

To write from the Chat screen for a tenant, add `web: { write: true }` to its `tenant.yaml` and restart `nightshift`. There is no sign-in: the page is open on this machine only. A tenant without the switch shows the Chat screen read only.

Working without Slack: set `chat: { adapter: inbox }` and `web: { write: true }` in the tenant's `tenant.yaml`. The Chat screen then carries the whole conversation: new tasks, replies, every card button, Promote and Hold, and the tenant's own messages such as the morning digest under "From Nightshift". What is lost: a notification arrives only while the Chat tab is open (press "Notify me when a card waits" once), quiet hours and reminders have nothing to hold back, and a promotion to a `production` environment has no button outside chat until the owner answers `docs/decisions.md` question 32, so keep chat for a tenant with one.

Stop it with `docker compose stop ui`. Rotate `ui_token` as in [Rotate secrets](backup-and-secrets.md#rotate-secrets), then restart `nightshift` and `ui`.
