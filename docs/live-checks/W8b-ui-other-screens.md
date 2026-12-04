# Read-only web UI: the screens not opened yet

- What. The screens of [W6 and W7](../plan/ui/README.md) that the first live run ([`W8`](W8-read-only-ui.md)) did not open: Activity, Decisions, Spend, Health, Memory, Rules, Agents and Tools.
- Run. On the stable instance with the `ui` profile up, open each screen at <http://127.0.0.1:3100> for the `nightshift` tenant. Activity: press "Older events" until the end, no event twice. Decisions: a decision shows who and what, and its pull request link opens. Spend: the 24-hour numbers match the door's `counters` tool. Memory: search a word from a finished task. Agents: a prompt matches its `roles/<name>.md`. Tools: the tools match `nightshift mcp`.
- Expect. Every screen loads without an error text, shows real data of the tenant and no id, hash or JSON; the browser's network tab shows only `GET` requests.
Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: every tab of the three tenants and four task pages, 77 screens at 1440×900 and 390×844, answered 200 with no console error and only `GET` requests; `POST`, `PUT` and `DELETE` got 405. Activity pressed to the end shows no event twice (95, 1003 and 488 events). Spend's 24-hour numbers equal the door's `counters` for each tenant. The Lead prompt on Agents equals `roles/lead.md` at the tag, and Tools lists the same 16 names as `nightshift mcp`. Found: Agents shows no model for `builder` and `reader`. Not reported: the Decisions link, the Memory search, and whether a screen shows an id, hash or JSON.

Where: stack
Status: pending
