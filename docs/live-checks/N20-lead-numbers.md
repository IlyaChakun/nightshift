# Lead's numbers match the timelines

Plan: `docs/plan/mvp-followups/N20-lead-quality-numbers.md`; research: `docs/research/lead-quality.md`. Runs on the owner's Mac stable instance, on a tag that holds N20, against the market-brain tenant (read only).

1. Run `nightshift status` for the tenant over a window that holds market-brain tasks 1037 and 1038 (2026-12-02, 10:00 to 18:07 UTC), and read the door's `counters` tool for the same window.
2. Read both tasks with `nightshift status --task 1037` and `--task 1038`, and count the spec cards, Edits, Revisits and `lead.rejected` by hand.

Expect: the line reads `Lead: 6 specs, 1 clean, 3 edits, 2 revisits, 19 of 28 jobs sent back` (the research note's table), the `counters` result carries the same numbers under `lead`, and the morning digest of the next day shows the line when a spec card was shown. A window with no spec card shows no line. If the numbers differ, the hand count and the query disagree: read which events the query used (`LeadCardEvents`, `LeadJobStats` in `internal/data/book/queries/summary.sql`) before changing either. Not proven on fakes: that real timelines use the event names the query reads (`lead.spec`, `lead.rejected`, `lead.failed`, moves `edit`, `revisit`, `pr_opened`).

Run 2026-12-03, by the Mac thread's account on `factory-stable-2026-12-03` (02b6283), not read from here (no evidence path reported): `nightshift status` and `counters` agree with each other (12 specs, 5 clean, 4 edits, 2 revisits, 32 of 52 jobs sent back), but neither takes an end time, so the window of step 1 could not be set and the research table was not compared; fix: plan item N20b.

Where: stack
Status: pending
