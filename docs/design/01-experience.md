# Experience plane

> Part of the [Nightshift design](../design.md). How people and other agents reach the factory: chat, tracker and MCP doors and the control panel; what the factory measures is the Observability plane (section 27). A door turns a message into an event in the book; it decides nothing.

## 15. Doors and control panel

### Control panel: the Home tab of the Slack app

The factory's Slack Home tab is the panel where the owner acts (phone and desktop, same Socket Mode, no port, login or new service; Block Kit, up to 100 blocks, refreshed on open and on important events). The read-only web UI below only shows.

| Panel block | What is visible and what can be done |
|---|---|
| **In progress** | tasks by stage, role and provider, budget spent, thread link; pause, cancel |
| **Waiting for you** | review and decision queue with age, blast radius and reasons |
| **Switches** | review mode (`all` / `blast_radius` / `off`), SLA auto-merge, pause, parallelism, `weekly_share` |
| **Limits and spend** | weekly limit use (estimate), API credits left, tokens by role |
| **Quality** | escapes, Verifier returns, the owner's comments, rollbacks; the autonomy rung; rules in trial |
| **Task context** | what the agent received (`AGENTS.md`, standards and skills with SHAs, documents, level and reasons), transcript and trace links |
| **Blast radius rules** | the rules; "change" opens a form from which Lead makes a PR |

**Where settings live.** Static ones (roles, standards, blast radius rules, tenant pack) in git. Operational switches in the book's `settings` table, changed only from the panel or the owner's `/ns` command, each change a book event with author and time. At work, if the app is not allowed in the corporate Slack: `/ns status` in PR comments and the work instance's Grafana.

### Read-only web UI

A standalone React app (TypeScript) in the `ui` compose profile shows what the factory does; it changes nothing (ADR 0034). It reads a JSON API in `nightshift` that answers only `GET`, described by one OpenAPI file in `schemas/`.

| Screen | What it shows |
|---|---|
| Overview | every tenant with its open tasks, cards waiting for the owner, 24-hour counters, CI health and Lead's numbers |
| Tasks | open and recent tasks of all tenants, with state, repository and pull request |
| Task | one task's masked timeline: moves, jobs with time, tokens and cost, the spec, why a run stopped |
| Activity | the event log in the timeline's plain words, paged and filtered by tenant, task and kind group |
| Spend | jobs by role, model and tenant: time, tokens, cost, limit hits |
| Memory | the memory page and search of each tenant, as the door reader sees them |
| Agents | each role's harness, model and prompt file as the running image has it |
| Tenants | each tenant's repositories, doors, profile and review policy, without secrets |

- **What matters, not every field.** Each screen answers one question; lists show title, state, age and cost, and a text opens on a click. Ids, hashes, leases and payload JSON are not shown. Details: `docs/research/read-only-ui.md`.
- **The same read models as the doors.** Masked timelines, the one reader as reader `door`, no transcript, token, secret or raw row; Activity words events as the timeline does, through the same masker.
- **Local only.** The API binds on an internal compose network and needs a bearer token (`ui_token`, at least 32 characters) that the `ui` container's proxy adds; the app is published on `127.0.0.1` only.
- **Not shown.** Plan, status and live checks live in the repository: the app links to them.

### Other ways to talk to the factory

Slack is the default door, not a requirement. A tenant with `chat: { adapter: inbox }` gets the same task thread through other doors; thread, cards and decisions live in the book.

```mermaid
flowchart LR
  slack["Slack"] --> core
  cli["Terminal: nightshift inbox, reply, approve, status"] --> core
  mcpl["Claude Code or Desktop: nightshift mcp over stdio"] --> core
  mcpr["claude.ai project: the same server over HTTPS, off by default"] -.-> core
  core["Chat adapter and chat events"] --> book[("Book: task thread, cards, decisions")]
```

- **`inbox`** implements `Chat` on the book: `Post` stores the card in the thread; a reply or decision from any door becomes the same chat event as a Slack button, with the same checks (owner and approvers, card version, SHA binding), and records its `source` (`slack`, `cli`, `mcp`, `mcp-remote`).
- **The terminal**: `nightshift status` (`--task <id>` shows one task's moves, jobs and why a run ended), `inbox`, `reply <task> "text"`, `approve <task> [card]`, beside `task add` and `doctor`.
- **`nightshift mcp`** (official Go SDK `github.com/modelcontextprotocol/go-sdk`) wraps them as tools `task_add`, `status`, `inbox`, `reply`, the spec card's `approve`, `edit` and `reject`, and the Decision needed card's `continue`, `revisit` and `cancel`, and sends MCP server instructions with the workflow and the rule that a decision follows only the owner's own words. Over stdio the client starts it (`claude mcp add nightshift -- docker compose exec -T nightshift nightshift mcp`); no port. `inbox` reads a task's cards from its chat messages in the outbox, so it shows Lead's question, the spec card and an escalated task's Decision needed card on a Slack tenant too; the answer goes through `reply`, which a finished task refuses. Each decision tool is its card's button, with the same checks; `edit` and `revisit` carry the owner's note to Lead and `reject` an optional reason, recorded as the owner's message after the click lands. A task with no chat thread (added from the terminal or made from a health finding) gets one at its first door decision, as a door idea does, so the answer and Lead's next cards reach the owner. A decision names the card it answers (the card version from `inbox` or `status`; the terminal may leave it out for the card that waits now), so a spec the Lead replaced is refused, never approved unseen.
- **The remote door** serves the same tools over HTTPS for a claude.ai project: off by default, on with `mcp: { remote: { listen: 127.0.0.1:8765 } }` in `tenant.yaml`, behind an outbound tunnel the person starts (in compose it reaches nightshift only on the internal `door` network, where the door binds instead of loopback), with a token per tenant from `tenants/<name>/mcp_token` in the secrets directory (`mcp_token` when one tenant opens it); tenants on one port share a tunnel, and the token picks the tenant; each tenant's URL is `/mcp/<tenant>`, which must name the token's tenant (claude.ai takes one connector per URL). It may read status, a task's timeline with its pull request number and, on request, whole texts (`task_timeline`), the tasks changed in the last days, finished ones too (`recent`), the last morning digest (`digest`), the 24-hour `counters`, the project's earlier work by words (`search`, below) and the project memory page as chat shows it (`memory`), add tasks, answer Lead, approve, edit or reject a spec, and continue, revisit or cancel a stopped task (work still passes the gates); the read tools show book read models, never transcripts, tokens or raw rows; Merge to Prod, Rollback and settings only from Slack or the local terminal. A tenant turns door tools off with `mcp.tools_off` in `tenant.yaml`, on both doors.
- **Search and memory at the door** read only, through the one reader (section 13) as reader `door`: the tenant is the token's, visibility `all` only, kinds `task`, `task_outcome`, `note` and `learning` only, at most 10 hits, each with title, kind, source, date, a quote of at most 300 characters (masked before it is cut) and whether it is unverified. Each call is a book event (`door_searched`, `door_memory_read`) with the actor and the masked words. Remembering a fact stays the owner's chat command.
- `github-only` stays for the `team` profile, where people discuss in the pull request.
