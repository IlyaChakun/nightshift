# The morning digest reaches inbox tenants

Plan: DG2 in `docs/plan/mvp-followups/README.md`; source: the retro of 2026-12-19, which found no digest in the digest door since 2026-12-16 09:00 UTC, when every tenant moved to `chat: { adapter: inbox }`. Runs on the owner's Mac stable instance, on a tag that holds this fix.

1. Upgrade the stable instance to that tag; keep every tenant on `inbox`.
2. After the next `schedule.morning_summary` time of a tenant, call the remote door's `digest` tool for it (or open the web Chat screen, "From Nightshift").
3. Read the digest's "Factory health" line on pull requests beside the open pull requests of the repository and their labels.

Expect: step 2 shows a digest dated today, once per tenant; step 3 lists no pull request labeled `parked` or `on-hold` and counts them as "on hold not listed". No welcome note appears for an inbox tenant.

Where: stack
Status: passed 2026-12-21, `~/nightshift-evals/2026-12-21/` on the Mac (digest for all three tenants; held pull requests counted, by DG3); failed before on 2026-12-20, `~/nightshift-evals/2026-12-20/`, fix: DG3. The scheduled digest of 2026-12-22 also went out for all three tenants at 09:00 of their own time zone (a75cfae, `book.outbox` rows 827–829)
