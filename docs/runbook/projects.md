# Projects

Connect projects, run their previews and releases, and give them skills, packs and knowledge. Index: [`docs/runbook.md`](../runbook.md).

## Connect a project

1. **GitHub App.** Install the factory's App on the repository: GitHub > Settings > Applications >
   Installed GitHub Apps > your app > Configure > Repository access > add it. Without it the factory
   can neither fetch the repository nor open the onboarding PR. An empty repository needs a first
   commit (a README).
2. **Discover.** `nightshift tenant init <name> --discover --repo-dir <checkout>` writes drafts into
   `tenants/<name>/onboarding/`. They are not valid yet.
3. **Interview.** The `onboard-tenant` skill fills `project.yaml`, `tenant.yaml` and
   `blast-radius.yaml` there, then asks how you want the work done (scope, code quality, tests,
   docs, language, how far Lead clarifies, merging) and writes `how-we-work.md`. Answer each
   question or keep its default; the file goes into the project as `docs/how-we-work.md`, listed in
   `project.yaml: instructions`, and you change it later by a pull request there.
4. **Initialize.** `nightshift tenant init <name> --repo-dir <checkout> --open-pr owner/repo`
   validates the drafts, writes `tenants/<name>/tenant.yaml` (`tenant.yaml.proposed` beside a
   different one) and the PR's files into `tenants/<name>/pr/`, and opens a draft PR (the tenant's own
   `github_token`, else the App, else the instance's `github_token`, from `--secrets`). Without `--open-pr` it only checks and writes.
5. **CI.** A repository without CI gets `.github/workflows/verify.yml` in `tenants/<name>/pr/` and in
   the PR text. Commit it yourself: the App has no Workflows right, and the conductor waits until a
   check reports.
6. **Connect.** Merge the PR, create the tenant's chat channels and invite the bot, restart
   `nightshift`, then `nightshift tenant doctor <name> --repo-dir <checkout of main>`: no FAIL line.
   With `slack-app`, the factory then posts one note on how to work with it into the planning
   channel (else your chat), once, while the tenant has no task.

Before a restart or a PR, `nightshift config validate --config <instance dir> --repo-dir <checkout> --tenant <name>`
checks the instance, its tenants and the project's `.nightshift/` files against `schemas/`, and the
paths and stacks they name. It reads files only, so it needs no secrets and runs on a laptop; the
exit code is 3 when anything is an error.

`capacity.tasks` in `tenant.yaml` bounds how many of the tenant's tasks the factory starts: while that
many are in work, a new task stays `queued` (`nightshift status` shows it) until one is accepted or waits
for a person. A task sent back by a review, rollback or train conflict continues at once. Unset: no limit.
`capacity.previews` bounds running previews; a task due for one waits in `preview`. Unset: no limit; `0`: none. The sweep (every 10 minutes, every minute while a task waits in `preview`) removes a preview once its task ends, returns to work, is blocked or escalated, or waited `capacity.preview_hours` (default 24) since acceptance.
`budget.weight` (default 1) is the tenant's share of the workers: a free worker takes the oldest job of
the tenant with the fewest running jobs per weight: weight 2 gets about twice as many.
Each tenant is advanced by its own loop. A repository belongs to one tenant: the instance does not start
when two tenants list the same one in `repos`, and `nightshift config validate` reports it. To move a
repository to another tenant, first finish or cancel the old tenant's tasks on it.

To change a connected tenant later (stack, skills, instructions, blast radius, review mode, capacity),
give your agent the `configure-tenant` skill (`skills/own/configure-tenant/`): it edits the files,
runs `config validate` and `tenant doctor`, and opens a PR to the project. It never touches secrets,
egress or the live config: a `tenant.yaml` change comes to you as `tenant.yaml.proposed` beside the file
and a diff; put it in place and run `docker compose restart nightshift`.

To brief one role for a project, add `.nightshift/roles/<lead|builder|verifier>.yaml` with
`instructions: [docs/x.md]` (files of the repository) and `skills: [own/audit]` (ids from the shared set),
eight of each at most. It only adds; any other key, a bad path or a missing file skips the whole file
with a "role override skipped" warning in the log, and the role runs as the factory defines it.

To start planned steps without a dialogue, list the plan files in `.nightshift/project.yaml` as
`plan: { cards: [docs/plan/phase-0.md] }`. A card is a heading whose first word is its id, followed by
`Goal:`, `Acceptance criteria:` (a list), `Out of scope:` and `Check:`; a plan in another language adds
its words, for example `labels: { goal: [Цель], check: [Проверка] }`. Then write `#0.1.1` (or
`docs/plan/phase-0.md#0.1.1`) in the task: Lead writes the spec from the card in one reply, and the spec
card says "From plan card". A card that lacks a field takes the usual dialogue, and Lead says what is missing.

## Previews and releases on this machine

A project with `compose-local` in its `capabilities` gets a preview per task and a release at the merge, brought up by the `deployer` service (design section 17). A plain `docker compose up` starts no deployer; the first use needs these steps:

1. Run `deploy/init-secrets.sh` again: it adds `deployer_token` and keeps every other secret. Compose refuses to start `nightshift` without that file.
2. Pick a folder for the checkouts and export it, for example `export NIGHTSHIFT_DEPLOY_DIR=$HOME/nightshift-deploy` (default `/tmp/nightshift-deploy`). On macOS add it under Docker Desktop's file sharing; the service mounts it at the same path as on the host.
3. Start with `docker compose --profile deploy up -d --build`; `scripts/stable.sh` and `deploy/upgrade.sh` turn the profile on themselves.

Only the deployer holds the root-equivalent Docker socket. It reads the recipe from `main`. The recipe is one file: `include` and `extends` of another file are refused. Before `up` it refuses privileged mode, host networking, host paths, added capabilities and devices; a breaking preview returns to Builder. Without the profile, `compose-local` tasks wait at the preview step. The recipe's health checks decide; a project's smoke command is not run yet.

**Environments.** A tenant lists where a merged revision goes, in order, in `tenant.yaml` (design section 17, "Environments and promotion"): `environments: [{ name: local, promote: auto }, { name: prod, promote: button, production: true }]`, with the secret names and hosts each may use. The project gives each a target under `environments.<name>` in `project.yaml` (`release`, `rollback`, `smoke`, and the secret names and hosts it uses, from the tenant's list); a project that keeps `capabilities.release` gives it to the tenant's first environment, or to one `auto` environment named `release` when the tenant lists none. `nightshift config validate --config <dir> --tenant <name> --repo-dir <checkout>` refuses an environment the tenant does not list and a secret name or host outside its list. After the merge the factory deploys along the environments without a model: the first, then each `auto` environment whose last deployment held, with the recipe's health checks after each. It stops at a `button` environment, at an `auto` one that never had a deployment that held (a first deploy, or one after a rollback), and at one the project gives no target; a failed later environment is rolled back on its own and the ones before keep the revision. The release of `capabilities.release` always deploys after the merge, as before. The card to promote past a stop is plan item E3b; until then the stop is logged as `promotion stopped`.

The worker opens a preview as `http://ns-<tenant>-<task>.preview.internal:<container port>` through `egress-preview` (ADR 0028); you open its `127.0.0.1` port. Subnet clash: `NIGHTSHIFT_PREVIEW_SUBNET`; a second instance: `NIGHTSHIFT_ENV_PREFIX`. The release of `capabilities.release` runs as the compose project `ns-<tenant>-prod`; a named environment runs as `ns-<tenant>-env-<name>`, apart from it, so moving a release to a named environment starts a second stack beside the old one (stop the old one with `docker compose -p ns-<tenant>-prod down` once the new one is live).

## Several projects on one instance

One instance builds several projects at once, one tenant each (design section 17, ADR 0015).

1. **Add the tenant.** Make `tenants/<name>/tenant.yaml` in the instance config, for example with
   `nightshift tenant init` (see "Connect a project"). Each repository belongs to one tenant.
2. **Check before the restart:**
   `nightshift config validate --config <instance dir> --repo-dir <checkout> --tenant <name>`.
3. **Restart** with `docker compose restart nightshift`. Tenants are read at start; a running instance
   does not see a new directory. `nightshift doctor` then lists the tenants and their GitHub credential.
4. **Optional, its own GitHub account:** if its repositories belong to another account, give it
   `deploy/secrets/tenants/<name>/github_token` ([secrets](../secrets.md)).
5. **Share the instance.**
   - `capacity.tasks` in `tenant.yaml` bounds how many of its tasks run at once.
   - `budget.weight` sets its share of free workers.
   - Each tenant has its own conductor loop, so a slow project does not hold the others back.

**More than one project at a time on the subscription.**

- `claude-sub` ships with `concurrency: 1`, so two projects' jobs on it run one after the other.
- To run them side by side, raise `concurrency` on `claude-sub` in the instance's `providers.yaml` and restart.
- The claim keeps that number across all tenants. Every job then draws from the one plan limit (see
  [Who uses the model limit](models.md#who-uses-the-model-limit)).
- For factory worker jobs, a numeric `pools.<name>.monthly_usd`, including zero, requires a guaranteed maximum charge reserved before a worker starts. The current harnesses report usage after spending. Dispatch waits before creating a job for a capped provider and can choose another eligible primary. Previously queued jobs for the capped provider wait without a lease. Token prices alone do not bound the charge. The service logs the provider and pool on startup. An older queued job also waits if the configured provider was removed or its authentication, harness, key name or endpoint changed. A pool with `monthly_usd: null` has no factory monthly ceiling. A provider naming an undefined pool fails config validation. Standalone CLI evals and judges with explicit credentials run outside the worker queue.
- `weekly_share` in `providers.yaml` is not enforced yet. Before you raise `concurrency`, check what the
  tenants used last week:

```sql
SELECT tenant, count(*) AS jobs,
       sum((usage->>'input_tokens')::bigint + (usage->>'output_tokens')::bigint) AS tokens,
       count(*) FILTER (WHERE exit_reason = 'rate_limit') AS limit_hits
FROM book.jobs WHERE provider = 'claude-sub' AND finished_at > now() - interval '7 days'
GROUP BY tenant ORDER BY tokens DESC;
```

Limit hits in that week mean the plan is already full. Then either keep `concurrency` as it is, or list an
API provider ahead of `claude-sub` for the busier tenant's roles. An API provider costs money.

**Not yet built:**

- reloading tenants without a restart;
- a share of a provider per tenant;
- a uid per tenant, read-only toolchain data (M3b, M3c).

## Vendor an external skill

External skills are pinned by commit SHA in `skills/vendor.yaml` (design section 12). Adding or updating one needs the owner's Approve.

1. Add an entry: `id` (`<set>/<name>`), `repo` (https), `path`, `sha` (40 hex characters, never a branch or tag), `license`, `roles`, `applies_to`.
2. Run `nightshift skills sync --dry-run` and read the report. It refuses a missing license, a bad SHA, scripts, executable or binary files, links, hidden unicode and, when `gitleaks` is installed, secrets. Nothing is written while any entry is refused.
3. Run `nightshift skills sync` to write `skills/vendor/<id>/` (the skill, its license and `VENDORED.yaml`), and open a pull request with the report in its description.

A skill that is not in `skills/vendor/` is skipped by the worker with a warning.

## A language the factory has no pack for

Connect the project anyway: pin its tools in `mise.toml`, set `verify` (and `setup` for the dependency
install) in `.nightshift/project.yaml`. `tenant doctor` warns that no pack covers the stack. To add
structured checks, put a pack in the project at `.nightshift/stacks/<name>/pack.yaml` (the schema of
`stacks/*/pack.yaml`). A project pack with a factory pack's name replaces it for that project. The
folder is a protected path: the agent cannot change its own checks.

## Knowledge search

Full text search works out of the box. `postgres` runs the pgvector image, and a new data
directory gets the extension from `deploy/postgres/10-roles.sh`. To turn vector search on, apply
migrations (the embedding column appears when the extension exists) and set `search.embedder` in
`instance.yaml` to an embedding provider. Without it nothing is embedded and no extra traffic leaves.
A data directory made by the old alpine image cannot be reused (different base, uid and collations):
restore the book from a dump into a new volume. In a data directory that predates the extension run
`CREATE EXTENSION vector;` once as `postgres` in `book`.
