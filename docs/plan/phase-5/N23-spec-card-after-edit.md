# N23. A spec sent back always comes back as a card

State: open

Built, live check pending: [N23-spec-card-after-edit.md](../../live-checks/N23-spec-card-after-edit.md). This item turns `done` when that check passes.

Source: journey `owner-question` on the Mac upgrade to 95184a1 (task #102, 2026-12-02 23:44–00:29 UTC, by the Mac thread's account). The owner pressed Edit with a question ("which file will you add, and will you post the PR link?"). Lead answered both as a `blocker_or_summary` message without a spec, so the task sat in `grilling` with no card to press for 44 minutes until it was canceled. Each Lead turn of that task also went back once for naming `docs/prd/<slug>.md`, the PRD path its own spec planned, which `roles/lead.md` says need not exist.

What it does:

- A task in `grilling` that already had a spec (Edit or Revisit) takes a reply without a spec only as a `question` or `decision_needed`. Any other reply goes back to Lead once ("answer in `text` and send the spec again, the same one when nothing changes"); Lead's prompt says so from the start.
- When Lead sends such a reply again, the owner gets its answer on a card with the earlier spec and Approve, Edit and Reject, and a line that the spec did not change; the task is back in `spec`.
- The basis-path check of N22 no longer checks `prd_path`, and the PRD path of the reply's spec or of the task's latest spec is not a false citation in `basis.checked`.

Check: T1 `TestSpecLostOnlyAfterASpecAndWithoutAQuestion`, `TestPlannedPathsAreThePRDPathsOfTheTasksSpecs`; T4 `TestAnswerWithoutASpecAfterEditKeepsTheSpecCard`, `TestQuestionAfterEditReachesTheOwner` (`internal/control/dispatch/`).

Not in this item: a sibling task (T-2…) of a split spec, whose spec lives on the first task, keeps the old behaviour; a re-shown spec card writes no new `lead.spec`, so N20's counts see it as the earlier card; and a journey rule that flags any card-less `grilling` task; a question after Edit is a fair wait for the owner, and the journey records do not carry the reply type.
