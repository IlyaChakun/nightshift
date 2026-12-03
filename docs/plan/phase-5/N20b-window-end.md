# N20b. A window with an end for Lead's numbers

State: proposed

Source: the N20 live check of 2026-12-03 on 02b6283 ([N20-lead-numbers.md](../../live-checks/N20-lead-numbers.md)). `nightshift status` and the door's `counters` agreed with each other, but both count from a start time to now, so the check's window (2026-12-02, 10:00 to 18:07 UTC) could not be set and the research table could not be compared.

What to do: give the window an end. `LeadCardEvents` and `LeadJobStats` in `internal/data/book/queries/summary.sql` take `@until` beside `@since`; `summary.BuildLead` takes it; `nightshift status` gets `--since` and `--until` (RFC 3339) for the Lead line, and `counters` an optional `until`. The other numbers of the status keep their window, or move to the same one in the same PR.

Why not done at once: it changes two queries, the CLI, the door's tool schema and four callers (`summary.go`, `door.go`, the scenario test, the summary test), beyond a small fix beside the other gaps of that night.

Check: T3 on Postgres with one spec card inside the window and one after it; then rerun step 1 of the N20 live check.
