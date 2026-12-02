# J8. Journeys every night, not only before an upgrade

State: open

Source: the Mac upgrade of 2026-12-02. Two defects of the journeys themselves showed only at the upgrade, each costing a fix and another round: the check tenant had no Lead provider (J4, task #86 waited 45 min by the coordinator's account), and, by the coordinator's account, rule N11 makes Lead choose `merge:owner` for a docs change, which the docs journey judges a failure. A rule in `roles/` and the expectation in `internal/testing/journeyrun` can disagree, and no test without a model sees it.

What to do:

1. Run `nightshift eval journeys` on the development stack every night in the quiet hours, on the latest `main`, one session at a time (design section 12 for `claude-sub`). The run skips a night while a task of a real tenant is past `idea` and not ended, so it never pauses real work, and it stops when the subscription reports a limit. The morning digest names the findings with the task numbers.
2. A red night run opens a task for the factory on its own repository, like a code-scanning alert (`internal/control/periodic`).
3. Each run records its journeys for J7.

Decided (coordinator, 2026-12-02, within the owner's request of that day to catch these defects before an upgrade): nightly. It is reversible, costs nothing beyond the subscription, and weakens no protection; it uses subscription usage every night (an estimate: three journeys, 20–40 min of model time by the day's Mac timings).

Check: one night run on the Mac with its digest line; a planted rule conflict (a role line that asks for `merge:owner` on every task) turns the next night's digest red.
