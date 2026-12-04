# N20. Lead quality numbers from the book

State: open

Built, live check pending: [N20-lead-numbers.md](../../live-checks/N20-lead-numbers.md). This item turns `done` when that check passes.

Source: owner, 2026-12-02 ("who checks Lead besides me, and does it get better over time"); the decision is the owner's by delegation the same day and is recorded in `docs/decisions.md`. Research: [`docs/research/lead-quality.md`](../../research/lead-quality.md).

Why: nothing counts how often a spec had to be corrected, so no change to Lead can be shown to help. By hand, market-brain tasks 1037 and 1038 gave 6 spec cards, 1 clean, 28 Lead jobs, 19 sent back.

What to do: one query over `book.events` and `book.jobs` per tenant and window, no new table and no model:

- spec cards shown (`lead.spec` events);
- clean specs: approved, and the task reached a pull request with no Edit, no Revisit and no escalation in between;
- corrections by kind: Edit on a spec, Revisit after Approve, escalation in `building` before a pull request;
- Lead jobs per spec card, and the share of Lead jobs sent back or failed (`lead.rejected`, hard and soft apart, and `lead.failed`).

Show it in the door's counters tool, in `nightshift status`, and as one line in the morning digest: "Lead: 6 specs, 1 clean, 3 edits, 2 revisits, 19 of 28 jobs sent back". A window with no spec shows no line.

Check: T1 on the line's text; T3 on Postgres with a seeded history that holds one clean spec, one Edit, one Revisit and one escalation; a T4 assertion in the scenario test. Live check: the numbers for market-brain over 2026-12-02 match the table in the research note, read from the same timelines.

Not in this item: a cause per correction (a person reads the Edit text), dashboards, targets.
