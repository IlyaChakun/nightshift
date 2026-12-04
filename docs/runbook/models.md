# Models and agent runs

Pick models, give harness credentials, share the model limit and stop a runaway run. Index: [`docs/runbook.md`](../runbook.md).

## Choose a role's model and effort

Config decides which model a role runs and how hard it thinks, never the agent (ADR 0020).
Lead and Verifier ship with `claude-opus-5-5` at effort `high`. Builder keeps the CLI default.

| Setting | Role (`roles/*.yaml`) | Tenant (`tenant.yaml` `roles.<role>`) | Provider (`providers.yaml`) |
|---|---|---|---|
| Model | `model: { claude: <id>, codex: <id> }` | `model: { claude: <id> }` | `model: <id>` wins over both |
| Effort | `effort: high` | `effort: max` | none |

Use full model ids. An alias such as `opus` moves with the CLI version, so the schemas reject it.
The levels are `low`, `medium`, `high`, `xhigh` and `max`. On `claude` a model with fewer levels
runs at the highest one below the level you set; `codex` gets the level as it is. A job's `model` and `effort` (in `book.jobs.payload`) show
what each run was asked to use:

```sql
SELECT id, role, payload->>'model' AS model, payload->>'effort' AS effort FROM book.jobs ORDER BY id DESC LIMIT 10;
```

## Harness credentials

One file per credential in `deploy/secrets/harness/`; the file name is the variable the harness reads
and the provider's `key_env` names it.

- OpenAI (`codex-api`): `printf '%s' "$KEY" > deploy/secrets/harness/OPENAI_API_KEY`
- DeepSeek (`deepseek`): `printf '%s' "$KEY" > deploy/secrets/harness/DEEPSEEK_API_KEY`
- Claude on an API key (`claude-api`): `ANTHROPIC_API_KEY`.
- Claude on a subscription (`claude-sub`, personal instance only): run `claude setup-token` on a machine
  where you are signed in, then `printf '%s' "$TOKEN" > deploy/secrets/harness/CLAUDE_CODE_OAUTH_TOKEN`.
  The adapter drops every variable that would override it; one session at a time (design section 12).
  Never use it for company code or for other people.
- Codex on a ChatGPT plan (`codex-sub`, personal instance only): a Codex access token, which starts
  with `at-`. Only ChatGPT Business and Enterprise workspaces can create one, and only when an admin
  allows it ([Access tokens](https://learn.chatgpt.com/docs/enterprise/access-tokens), seen 2026-11-29
  in a search excerpt, page not opened). Plus and Pro have none: on those plans `codex-sub` cannot run
  yet (proposed item [S4b](../plan/mvp-followups/S4b-codex-plan-login.md)). Check the token on the Mac first:
  `printf '%s' "$TOKEN" | CODEX_HOME=$(mktemp -d) codex login --with-access-token`, then
  `printf '%s' "$TOKEN" > deploy/secrets/harness/CODEX_ACCESS_TOKEN`. The adapter passes no API key and
  forces the ChatGPT login, so a run never bills the API; one session at a time (design section 12).
  Never use it for company code or for other people.

Then `sudo chown 10001 deploy/secrets/harness/* && sudo chmod 0400 deploy/secrets/harness/*`, build with
`CODEX_VERSION=<version> docker compose build worker` (pin a version from `npm view @openai/codex version`, at least 0.172.0 for `codex-sub`;
for Claude set `CLAUDE_CODE_VERSION` from `npm view @anthropic-ai/claude-code version`; keep both in
`deploy/.env` so a later build does not drop a CLI) and add
the provider to the instance's `providers.yaml` and the role to the tenant's `providers`. Egress allows
`api.openai.com`, `api.deepseek.com`, and `chatgpt.com` with `auth.openai.com` for `codex-sub`, only; another endpoint needs its host in `deploy/egress-acl.yaml`.
Every worker holds every file in the directory, so keep only the keys you use there.

`nightshift eval run --harness claude` reads the same directory: pass `--secrets deploy/secrets` (it looks
in `<dir>/harness/`) and run it as a user who can read the files. It stops with "eval did not run" when the
credential for `--auth` is missing, and also when the CLI is not logged in, hits a limit or crashes; such
a task or case is never graded and no result is saved. The credential goes to the CLI through its environment only, never
to a command line, a log or a result file.

## Who uses the model limit

`claude-sub` runs `claude -p` with a subscription token (`claude setup-token`), so the factory's Builder,
Lead and Verifier draw from the same plan limits as the owner. The help article says that, signed in
with a plan, "the Claude Agent SDK and `claude -p` still draw from your subscription limits", and that
the monthly API credits of Max, Ultra and Team plans apply only to runs with an API key from a linked
Console organization ([Agent SDK and your plan](https://support.claude.com/en/articles/15036540-use-the-claude-agent-sdk-with-your-plan),
read 2026-11-25). The article does not name Claude Code on the web; that those cloud sessions share
the plan's limit is inferred (three sessions stopped together on 2026-11-24), not documented. Both the
development and the stable instance use the one token, and `claude-sub` allows one session at a time.

To see who spent what, from the book (`docker compose exec postgres psql -U postgres -d book`):

```sql
SELECT date_trunc('day', finished_at) AS day, provider, role, count(*) AS jobs,
       sum((usage->>'input_tokens')::bigint) AS input_tokens,
       sum((usage->>'output_tokens')::bigint) AS output_tokens,
       sum((usage->>'cache_read_tokens')::bigint) AS cache_read_tokens,
       count(*) FILTER (WHERE exit_reason = 'rate_limit') AS limit_hits
FROM book.jobs WHERE finished_at > now() - interval '7 days'
GROUP BY 1, 2, 3 ORDER BY 1, 2, 3;
```

Cache reads are usually most of what a job spends: every model call re-reads its whole context (`docs/research/token-economy.md`); jobs before L7a have none recorded. Compare the `claude-sub` rows with the times your own sessions hit a limit. Which credential a role runs on
is the operator's choice per instance: a personal instance may run on a subscription, an operator who
would rather not share the limit lists an API provider first in `providers:` (docs/setup.md, step 2),
and a work instance runs on API keys only (docs/setup.md, "A work instance").

## Stop a runaway agent run

The worker stops an agent run that hangs, loops or overspends (ADR 0019). A stopped job ends
with the exit `budget`, and its result says why, for example
`{"stopped":"loop: Bash called 6 times in a row with the same input"}`.

| Rule | Worker default (`nightshift work` flag) | Role (`roles/*.yaml` `limits`) | Tenant (`tenant.yaml` `budget.run`) |
|---|---|---|---|
| No output for a while | `--stall-after 30m` | `stall_minutes` | `stall_minutes` |
| The same tool call in a row | `--repeat-limit 6` | `repeat_limit` | `repeat_limit` |
| Tokens of one run | the role's `tokens` | `tokens` | `tokens` |
| Dollars of one run | none | `cost_usd` | `cost_usd` |

Each column overrides the one to its left; an absent key inherits, and `0` switches the
rule off. Dollars are priced from tokens with the provider's `price`, so the dollar cap needs
a `price` on the provider; a subscription provider has none.
