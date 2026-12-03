# Read-only web UI: the screens not opened yet

- What. The screens of [W6 and W7](../plan/ui/README.md) that the first live run ([`W8`](W8-read-only-ui.md)) did not open: Activity, Decisions, Spend, Health, Memory, Rules, Agents and Tools.
- Run. On the stable instance with the `ui` profile up, open each screen at <http://127.0.0.1:3100> for the `nightshift` tenant. Activity: press "Older events" until the end, no event twice. Decisions: a decision shows who and what, and its pull request link opens. Spend: the total matches `nightshift status` counters for the same days. Memory: search a word from a finished task. Agents: a prompt matches its `roles/<name>.md`. Tools: the tools match `nightshift mcp`.
- Expect. Every screen loads without an error text, shows real data of the tenant and no id, hash or JSON; the browser's network tab shows only `GET` requests.
Where: stack
Status: pending
