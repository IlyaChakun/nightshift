# MCP door: inbox on a Slack tenant, Continue and Cancel, refused replies

Plan: `docs/plan/doors/README.md`, item I10; source: the MCP door test of 2026-11-29 (gaps 1, 2, 3, 5). Runs on the owner's Mac stable instance, on a tag that holds I10, from the claude.ai connector of a Slack tenant.

1. `task_add` a one-line docs task. When Lead asks or posts the spec, `inbox` shows that card with its text and `version`, the same as the Slack thread.
2. `reply` to the question: `inbox` no longer lists it. `approve` the spec with the card version from `inbox`.
3. Take a task into `escalated` (a stopped job, or one already there): `inbox` shows its Decision needed card; `continue` with that card's version moves it to `building`, and the Slack thread gets "Continuing with a fresh budget.".
4. `cancel` an escalated task: it ends `canceled`. `reply` to it then fails with "reads no more messages", and `task_timeline` shows no new owner message.
5. With the other tenant's connector, `continue` and `cancel` on this tenant's task fail with "has no task".
6. A Builder return in `task_timeline` names the blocking rules, for example "the checks found problems (verify.failed)".

Expect: every decision records the actor `mcp-remote:<owner>`. Not proven on fakes: the Slack twin stands in for Slack, so whether the inbox text matches what Slack shows is checked only here.

Status: pending
