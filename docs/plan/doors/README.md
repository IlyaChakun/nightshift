# Stream — other doors besides Slack

Owned by the session working on this stream; another session asks it and does not edit this file. Rules and limits: `docs/plan.md`.

Done when: a tenant without Slack, or one who works from their own Claude, drives the same task thread through the book (design section 15, ADR 0006).

## Status

- Last done: I6 (#507), I7 (#508), I6b (#510); a URL per tenant `/mcp/<tenant>` and a tunnel that says plainly when its domain is held elsewhere (#516). I8 ran on the Mac on factory-stable-2026-11-29.3: claude.ai and Codex CLI reached both tenants.
- Next: a connector guide for claude.ai and Codex; rerun I8 steps 3 and 5 on a tag with #516.
- Not verified live: the path check and the tunnel retry (#516), the Codex desktop app.

## Items

Slack stays the default. A tenant without Slack, or one who works from their own Claude, drives the
same task thread through the book (design section 15, ADR 0006). They start after phase 3 items 18, 16
and 17, one item per PR, in this order. The tenant schema value `inbox` needs the owner's review.

- [x] I1–I3. inbox adapter, CLI `status`, `inbox`, `reply`, `approve`, and `nightshift mcp` over stdio
- [x] I4–I5. remote door over HTTPS (off by default, loopback, short-scope token; T6); `nightshift setup` picks the door
- [x] I6. `feat(deploy): reach the remote door` — opt-in `tunnel` profile whose ngrok agent shares nightshift's
  loopback (decision 17); a token per tenant (`tenants/<name>/mcp_token`), so tenants on one address share
  the tunnel and a connector reaches only its own tenant; T6. Live check pending (I8)
- [x] I6b. `fix(deploy): the tunnel on its own network` — the ngrok agent sits on an internal `door` network plus
  `internet`, never on core, jobs or deploy; nightshift binds the door on its `door` alias
  (`--remote-door-host nightshift-door`) instead of loopback (review of #507); T6. Live check pending (I8)
- [x] I7. `feat(mcp): read tools for results` — `task_timeline` (as `nightshift status --task`), `digest` (the
  last queued morning digest, no code host call), `counters` (24-hour tasks, jobs, tokens, cost, limit hits); T1, T3
- [ ] I8. Live check on the Mac (decision 7): a claude.ai connector with a static bearer reaches the door through
  the tunnel, Codex connects with `bearer_token_env_var`; then fix the beta line in design section 25
