# The digest counts held pull requests, and web Chat shows plain text

Plan: DG3 in `docs/plan/mvp-followups/README.md`; source: the DG2 live check of 2026-12-20 (15 parked pull requests of `nightshift` counted nowhere) and the review of #692 (web Chat "From Nightshift" showed `&amp;` and door actor ids). Runs on the owner's Mac stable instance, on a tag that holds this fix.

1. Upgrade the stable instance to that tag; keep every tenant on `inbox`.
2. After the next `schedule.morning_summary` time of `nightshift`, call the remote door's `digest` tool for it.
3. Open the web Chat screen of `nightshift`, "From Nightshift", and a task thread with a card whose text has `&`, `<` or `>` (a promotion card names task titles).

Expect: step 2 says "nothing idle (N pull requests on hold)" in the head line, where N is the number of open pull requests labeled `parked` or `on-hold` idle for 24 hours or more. Step 3 shows `&`, `<` and `>` as typed, never `&amp;`, `&lt;` or `&gt;`, and no `mcp-remote:` or `mcp-local:` id.

Where: stack
Status: failed 2026-12-21, `~/nightshift-evals/2026-12-21/` on the Mac (held count, factory cards and door ids pass; the owner's own Slack words in task threads still show `&amp;` and `&lt;`), fix: DG4
