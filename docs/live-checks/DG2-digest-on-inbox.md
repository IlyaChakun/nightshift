# The morning digest reaches inbox tenants

Plan: DG2 in `docs/plan/mvp-followups/README.md`; source: the retro of 2026-12-19, which found no digest in the digest door since 2026-12-16 09:00 UTC, when every tenant moved to `chat: { adapter: inbox }`. Runs on the owner's Mac stable instance, on a tag that holds this fix.

1. Upgrade the stable instance to that tag; keep every tenant on `inbox`.
2. After the next `schedule.morning_summary` time of a tenant, call the remote door's `digest` tool for it (or open the web Chat screen, "From Nightshift").
3. Read the digest's "Factory health" line on pull requests beside the open pull requests of the repository and their labels.

Expect: step 2 shows a digest dated today, once per tenant; step 3 lists no pull request labeled `parked` or `on-hold` and counts them as "on hold not listed". No welcome note appears for an inbox tenant.

Where: stack
Status: failed 2026-12-20, `~/nightshift-evals/2026-12-20/` on the Mac (digest reaches all three tenants; the 15 parked pull requests of `nightshift` are counted nowhere on a healthy day), fix: DG3
