# MCP door: inbox on a Slack tenant, decisions, recent tasks

Plan: `docs/plan/doors/README.md`, items I10, I11 and I13; source: the MCP door test of 2026-11-29 (gaps 1, 2, 3, 5). Runs on the owner's Mac stable instance, on a tag that holds I10, from the claude.ai connector of a Slack tenant.

1. `task_add` a one-line docs task. When Lead asks or posts the spec, `inbox` shows that card with its text and `version`, the same as the Slack thread.
2. `reply` to the question: `inbox` no longer lists it. `approve` the spec with the card version from `inbox`.
3. Take a task into `escalated` (a stopped job, or one already there): `inbox` shows its Decision needed card; `continue` with that card's version moves it on (to `building`, or back to the Verifier's review or acceptance when the Verifier stopped it), and the Slack thread gets "Continuing with a fresh budget.".
4. `cancel` an escalated task: it ends `canceled`. `reply` to it then fails with "reads no more messages", and `task_timeline` shows no new owner message.
5. With the other tenant's connector, `continue` and `cancel` on this tenant's task fail with "has no task".
6. A Builder return in `task_timeline` names the blocking rules, for example "the checks found problems (verify.failed)".
7. Item I11: `task_timeline` of a released task gives its `state` and `pr`; with `full: true` the spec line is whole. `recent` lists that task after it is released; `counters` shows `cache_read_tokens` above zero after a job.
8. Item I13: on a new spec card, `edit` with the card version and a note: the task goes to `grilling`, the Slack thread gets "What should change?", and Lead's next card answers the note. `edit` without a note fails with "needs the owner's note".
9. `reject` the next spec card with a reason: the task ends `rejected`, and `task_timeline` with `full: true` shows the reason as the owner's message.
10. On an escalated task, `revisit` with a note: it moves to `grilling` and Lead answers. In a new claude.ai chat, ask the model what the Nightshift connector's server instructions say: record whether it quotes them (claude.ai showing them is unverified; Claude Code shows them).

Expect: every decision records the actor `mcp-remote:<owner>`. Not proven on fakes: the Slack twin stands in for Slack, so whether the inbox text matches what Slack shows is checked only here.

Where: outside
Status: passed 2026-11-29 on `factory-stable-2026-11-29.5` (7acf2e5) except the claude.ai question of step 10, by the Mac thread's account (raw results `~/nightshift-evals/2026-11-29/live-checks-29.5.txt` and `I10-results.txt`, not read from here). On tag .4 (f1c299a) steps 1, 2, 4 to 9 passed over the stdio door on `example-solo` (actor `mcp:<owner>`), and 3 and 10 failed for a task added from the terminal (fix: plan doors I14); on tag .5 steps 3 and 10 passed. The actor `mcp-remote` passed 2026-12-02 on market-brain task 1038: its `task_timeline` records `edit` (13:01 UTC), `approve` (13:19, 14:25) and `revisit` (13:42) by `mcp-remote:<owner>` from a claude.ai project. Not checked: whether claude.ai shows the server instructions to its model (a Claude Code session through the public door did receive them). Found on .5: on a task added through a door, "Continuing with a fresh budget." goes outside the task thread (fix in the thread that owns the chat replies).
