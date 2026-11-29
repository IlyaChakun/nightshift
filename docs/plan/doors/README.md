# Stream — other doors besides Slack

Owned by the session working on this stream; another session asks it and does not edit this file. Rules and limits: `docs/plan.md`.

Done when: a tenant without Slack, or one who works from their own Claude, drives the same task thread through the book (design section 15, ADR 0006).

## Status

- Last done: I14: a door decision gives a task without a chat thread one (live check I10 found it); I13 before it. I10 ran on the Mac on factory-stable-2026-11-29.4: all but steps 3 and 10 passed.
- Next: rerun [I10](../../live-checks/I10-door-decisions.md) steps 3 and 10 on a tag with I14; rerun I8 steps 3 and 5 on a tag with #516.
- Not verified live: steps 3 and 10 of I10, I14, the actor `mcp-remote` on a decision, whether claude.ai shows server instructions to its model, the path check and the tunnel retry (#516), the Codex desktop app.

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
- [ ] I10. `fix(door): decide from claude.ai` — `inbox` reads a task's cards from the outbox, so a Slack tenant's
  inbox shows Lead's question, the spec and the Decision needed card; tools `continue` and `cancel` with the chat
  buttons' checks; `reply` refuses a finished task; a Builder return names the blocking rules (MCP door test
  2026-11-29, gaps 1, 2, 3, 5); T1, T3. Gap 3 itself was #512 (task #1023 ran on a tag without it). Built;
  [live check pending](../../live-checks/I10-door-decisions.md)
- [ ] I11. `feat(door): what happened` — `task_timeline` with the task's state, PR number and, with `full`, whole
  texts; a `recent` tool for the tasks of the last days, finished ones too; `counters` adds `cache_read_tokens`
  (gaps 4, 6, 8); T1, T3. Built; [live check pending](../../live-checks/I10-door-decisions.md) (step 7)
- [ ] I12. `fix(periodic): health tasks need no code host` — a task for an idle PR opens only on failing CI that
  nightshift read and passes in; unread or unreadable CI waits for a later run (gap 7, after C7 in #511); T1, T3.
  Built; live check: [onboarding](../../live-checks/onboarding-new-tenant.md) step 5
- [ ] I13. `feat(door): every card button and a workflow for agents` — tools `edit` and `revisit` (the owner's
  note goes to Lead and wakes it) and `reject` (optional reason), with the chat buttons' checks and the card
  version; MCP server instructions with the workflow and the owner's-words rule; each description says when
  to use the tool, what it returns and what it refuses; names kept (owner's ask 2026-11-29); T1, T3. Built;
  [live check pending](../../live-checks/I10-door-decisions.md) (steps 8–10)
- [ ] I14. `fix(door): a decision on a task without a chat thread` — a task added from the terminal or made
  from a health finding has no thread; a door decision first gives it one as `task_add` does (`IdeaThread`),
  so the answer to the click and Lead's spec after a Revisit reach the owner; a Revisit with no chat at all
  is refused (live check I10 steps 3 and 10); T3. The same case from a chat button (a Revisit on the owner-chat
  card of such a task) belongs to the owner of `internal/control/doors/chat.go`. Built;
  [live check pending](../../live-checks/I10-door-decisions.md) (steps 3, 10)
