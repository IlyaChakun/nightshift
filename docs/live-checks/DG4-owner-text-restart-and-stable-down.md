# Owner's Slack words as typed, stable back after Docker restarts, a clear upgrade stop

Plan: DG4 in `docs/plan/mvp-followups/README.md`; source: the DG3 live check of 2026-12-21 (owner's Slack words showed `&amp;`; the stable instance stayed down after Docker Desktop quit, so the 09:00 digest was missed; an upgrade with stable down printed "pause the stable worker", then "cannot read the stable book"). Runs on the owner's Mac stable instance, on a tag that holds this fix.

1. Upgrade the stable instance to that tag.
2. Open web Chat of `market-brain`, tasks #1052 and #1056.
3. Quit Docker Desktop, start it again, wait a minute, then run `scripts/stable.sh compose ps`.
4. With stable stopped (`scripts/stable.sh compose stop`), run `deploy/upgrade.sh --check-only`; start stable again after.

Expect: step 2 shows a task started in Slack after the upgrade with `&&` in its title as typed in the thread list; older titles keep their escaping. It also shows "cd web && npm ci" (#1052, entry `e2382`) and "FirstToken <= 0" (#1056, entry `e2612`) in the owner's own lines. Step 3 lists every long-running service as running, without a manual `up`. Step 4 stops at once with "the stable instance is not running", and prints no "pause the stable worker".

Where: stack
Status: pending
