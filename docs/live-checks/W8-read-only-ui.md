# Read-only web UI on the owner's Mac

- What. [W1 to W8](../plan/ui/README.md), [ADR 0034](../adr/0034-read-only-web-ui.md) and [ADR 0035](../adr/0035-read-ui-technical-decisions.md).
- Run. After a stable upgrade, `scripts/stable.sh compose --profile ui up -d ui` ([runbook](../runbook/run.md#the-web-ui)); open <http://127.0.0.1:3100>. Compare one task's timeline with `nightshift status --task <id>`, the Lead prompt with `roles/lead.md` at the running tag, then send a `POST` to the API through the proxy.
- Expect. The app shows the `nightshift` and `market-brain` tenants; the timeline matches the terminal; the Lead prompt matches the file; the `POST` gets 405; the API is unreachable without the token and from the worker network.
Where: stack
Status: pending
