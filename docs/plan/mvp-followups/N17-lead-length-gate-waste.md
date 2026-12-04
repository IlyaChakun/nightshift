# N17. Lead turns lost to the length and coverage gates

State: open

Progress: the owner asked for it on 2026-12-02. Built: the length and retry part (#546); the coverage check ignores `#N`, `owner/repo#N`, "PR 15" and "задача 1030"; a `source_quote` matches the owner's words without regard to quote marks, dashes, case or formatting and may shorten them with "…" (never over a negation or a changed sign); a role result that misses its schema by a detail is repaired instead of failing the run. Replayed on the owner's messages and final spec of market-brain task 1038, the coverage check also skips pointers ("AC-4", "T-1", "вариант 1", "фазу 1", "разделу 1.2", "item 3"), the spec's own field names and "MVP", and matches a quoted Russian phrase in another case by stem; a step number stays checked. Live check pending.

Source: live run on the market-brain tenant, 2026-12-02 (task #1037, plan review through Slack). Of 11 Lead jobs (134–144), 7 were bounced by a gate: four by `understood` at 26–27 words against 25 (`internal/control/leadreply/leadreply.go`), one by the whole reply at 65 words against 60, which ended the turn as `lead.failed` and posted "Не получилось ответить. Напиши ещё раз, я повторю." (`internal/control/dispatch/lead.go`), and three soft rejections by the coverage check for owner words "15", "1030" and a quoted phrase that the spec already carried (`internal/control/dispatch/coverage.go`). By the task timeline the bounced jobs cost $3.05 of $4.62, and the owner had to retype once. The spec card still showed "Not found in the spec: 15".

What to do:

- A reply that misses a word limit by a small margin does not cost a model turn: the dispatcher trims `understood` to its limit at a word boundary, or sends it back with the exact overrun once, and only a second miss counts.
- When the one repair also fails, the factory runs Lead once more with the error instead of asking the owner to write again; the blocker card says what failed and that nothing is needed from the owner.
- The coverage check ignores numbers, `#N` references and PR/task ids, and counts an owner phrase as covered when a criterion quotes it in `source_quote`. The card does not show "Not found in the spec" when nothing is missing.

Check: T1 on `leadreply.Check` with replies 1–5 words over each limit; T1 on the coverage word list with numbers, `#1030` and a quoted phrase; a T4 scenario in which Lead's first two replies are over the limit and the owner still gets one question without retyping. Live: one sandbox task on the Mac; the timeline shows no `lead.rejected` for a word overrun.
