# Connect claude.ai and Codex to the factory

A claude.ai project or Codex controls one tenant through the remote MCP door: one connector per
tenant, its own URL `https://<domain>/mcp/<tenant>` and its own bearer token. Host setup (ngrok,
tokens, tunnel): [Remote door through ngrok](run.md#remote-door-through-ngrok). Facts marked
**live** ran on the Mac on factory-stable-2026-11-29.3 (`~/nightshift-evals/2026-11-29/I8-door.txt`).

## What a connector can do

Each connector is one tenant; there is no connector for the factory as a whole.

| | Can | Cannot |
|---|---|---|
| Tools | `status`, `inbox` (Lead's questions, spec cards, Decision needed cards), `task_add`, `reply` (open tasks only), `approve`, `edit` (with a note) and `reject` (a spec), `continue`, `revisit` (with a note) and `cancel` (a stopped task), `task_timeline` (state, PR number, `full` for whole texts), `recent` (tasks of the last days, finished ones too), `digest`, `counters` | merge to prod, rollback, change settings, read code or transcripts |
| Decisions | recorded with the actor `mcp-remote`; work still passes every gate | a decision on a card that was replaced (the card version is checked) |

## The factory tenant and a product tenant

| | `nightshift` | a product tenant, e.g. `market-brain` |
|---|---|---|
| Repository | the factory itself (it develops itself) | the product |
| claude.ai project | the Nightshift project | that product's own project |
| A task added here | changes the factory; lands on the stable instance only after an upgrade (`scripts/stable.sh`) | changes the product |
| When the factory is broken | the connector may be down with it: fix it from a repository session or the terminal | the same factory serves it, so the same applies |

Enable a connector only in its own tenant's project, so a product conversation never queues work
on the factory and the other way round.

## claude.ai

1. Copy the header value to the clipboard on the host (macOS):
   `printf 'Bearer %s' "$(cat deploy/secrets/tenants/<tenant>/mcp_token)" | pbcopy`
2. In claude.ai, Add custom connector (**unverified** where the button sits for your plan). URL `https://<domain>/mcp/<tenant>`.
3. Authentication: pick **No sign-in**. The form selects "Sign in now" by itself.
4. Request headers > Add header: name `Authorization`, value from the clipboard.
5. Enable the connector in that tenant's project, start a new conversation and ask for `status`.

Learned live:

- claude.ai refuses a second connector with a URL it already has in the organisation, so each
  tenant has its own path. On a release with #516, a token used on another tenant's path gets 401.
- A conversation started before the connector was added may not see it; start a new one. A
  claude.ai project session on 2026-11-29 got both tenants' tools a few minutes after they were
  added, and `status` on each listed only that tenant's task.

## Codex CLI

Codex CLI reaches the door as a streamable HTTP server with a bearer token from an environment
variable (**live**: codex-cli 0.172.0, `status` on both tenants; [Codex MCP docs](https://learn.chatgpt.com/docs/extend/mcp.md), read 2026-11-29 by the Mac thread).

Steps (**live**, run by the owner 2026-11-29; replace `<domain>` and `<checkout>`):

1. `codex mcp add nightshift-market-brain --url https://<domain>/mcp/market-brain --bearer-token-env-var NIGHTSHIFT_MARKET_BRAIN_TOKEN`
2. `codex mcp add nightshift-factory --url https://<domain>/mcp/nightshift --bearer-token-env-var NIGHTSHIFT_FACTORY_TOKEN`
3. In `~/.zshrc`, so the tokens reach Codex only and not every program of the shell:

   ```sh
   codex() {
     NIGHTSHIFT_MARKET_BRAIN_TOKEN="$(cat <checkout>/deploy/secrets/tenants/market-brain/mcp_token)" \
     NIGHTSHIFT_FACTORY_TOKEN="$(cat <checkout>/deploy/secrets/tenants/nightshift/mcp_token)" \
       command codex "$@"
   }
   ```

4. Open a new terminal, run `codex`, ask "call status on nightshift-market-brain" and allow the prompt.

- `codex exec` (no approvals) refuses a tool call with "MCP tool call requires approval". Approve
  only the read tools, never `approve` or `task_add`, in `~/.codex/config.toml`:

  ```toml
  [mcp_servers.nightshift-market-brain.tools.status]
  approval_mode = "approve"
  ```

`codex mcp add` writes to the user-level `~/.codex/config.toml`, so the servers show in every
Codex session on the machine. Remove one with `codex mcp remove <name>` (in codex-cli's source,
`codex-rs/cli/src/mcp_cmd.rs`, read 2026-11-29). To give one run one tenant instead, pass the keys
per run (**live**, I8 step 5):

```sh
NIGHTSHIFT_MARKET_BRAIN_TOKEN="$(cat <checkout>/deploy/secrets/tenants/market-brain/mcp_token)" codex \
  -c mcp_servers.nightshift-market-brain.url=https://<domain>/mcp/market-brain \
  -c mcp_servers.nightshift-market-brain.bearer_token_env_var=NIGHTSHIFT_MARKET_BRAIN_TOKEN
```

A project can instead hold the servers in its own `.codex/config.toml` (same `[mcp_servers.<id>]`
keys) once Codex trusts that folder: [Codex MCP docs](https://learn.chatgpt.com/docs/extend/mcp.md),
read 2026-11-29 by the Mac thread, **not run**.

**Unverified:** the Codex desktop app and IDE extension, which likely do not read the shell's environment.

## When it does not answer

| Symptom | Cause | Fix |
|---|---|---|
| 401 | wrong token, or another tenant's path | copy the header again from that tenant's `mcp_token` |
| tunnel log "already online from another ngrok agent", or 502 `ERR_NGROK_8012` | another agent of the ngrok account holds the domain and forwards to its own upstream | stop that agent, or use another account or domain |
| connector missing in the conversation | the conversation is older than the connector | start a new conversation |
| refused connection in the tunnel log | `nightshift` restarted | `scripts/stable.sh compose --profile tunnel up -d tunnel` |
