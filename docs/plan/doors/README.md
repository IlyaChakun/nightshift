# Stream — other doors besides Slack

Owned by the session working on this stream; another session asks it and does not edit this file. Rules and limits: `docs/plan.md`.

Done when: a tenant without Slack, or one who works from their own Claude, drives the same task thread through the book (design section 15, ADR 0006).

## Status

- Last done: I6 (the `tunnel` profile with ngrok; a token per tenant, so tenants share one address and the token picks the tenant).
- Next: I7 (read tools), I6b (the tunnel on its own network), then the live check I8 on the Mac (`docs/live-checks/I8-remote-door-claude-ai.md`); it needs the owner's ngrok account.
- Not verified live: the remote MCP door and the tunnel (decision 7).

## Items

Slack stays the default. A tenant without Slack, or one who works from their own Claude, drives the
same task thread through the book (design section 15, ADR 0006). They start after phase 3 items 18, 16
and 17, one item per PR, in this order. The tenant schema value `inbox` needs the owner's review.

- [x] I1–I3. inbox adapter, CLI `status`, `inbox`, `reply`, `approve`, and `nightshift mcp` over stdio
- [x] I4–I5. remote door over HTTPS (off by default, loopback, short-scope token; T6); `nightshift setup` picks the door
- [x] I6. `feat(deploy): reach the remote door` — opt-in `tunnel` profile whose ngrok agent shares nightshift's
  loopback (decision 17); a token per tenant (`tenants/<name>/mcp_token`), so tenants on one address share
  the tunnel and a connector reaches only its own tenant; T6. Live check pending (I8)
- [ ] I6b. `fix(deploy): the tunnel on its own network` — the ngrok agent shares nightshift's network namespace,
  so it reaches the core, jobs and deploy networks; give it an internal `door` network plus `internet` and
  have nightshift serve the door there only (review of #507); T6. Before I8
- [ ] I7. `feat(mcp): read tools for results` — `task_timeline` (as `nightshift status --task`), `digest`
 , `counters` (24-hour task, token and cost counts behind Grafana); T1
- [ ] I8. Live check on the Mac (decision 7): a claude.ai connector with a static bearer reaches the door through
  the tunnel, Codex connects with `bearer_token_env_var`; then fix the beta line in design section 25
