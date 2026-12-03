# Stream — Real-life journeys before each upgrade

Owned by the session working on this stream; another session proposes an item as a new file here. Rules and limits: `docs/plan.md`. Source: the owner, 2026-11-29, who approved the coordinator's proposal: unit and scenario tests check each part alone, while the defects of the first real tenant came from the joins and from real data. A 180 KB patch ending in a blank context line never applied and its task sat in `building` with no word in Slack; an owner question got no answer; the thread never named the pull request.

Done when: every item below is merged with its test, `deploy/upgrade.sh` runs the journeys before it tags a release, and one upgrade on the owner's Mac ran them green (live check `docs/live-checks/J2-journeys-before-upgrade.md`).

## Status

- Last done: live checks of 2026-12-03 on 02b6283: J2 passed with J9 and J11 (journeys 3 of 3); J4 step 1 and J13 step 1 passed. Before them: J13, J4, J9, J11, J2, J3 (#532), J1 (#531).
- Next: J4 step 2 (a Slack idea on a tenant without Lead) and J13 step 2 (a second upgrade run on one commit) at the next upgrade on the owner's Mac; then the stream is done.
- Open: none. `pr_in_thread` matches the thread note of #529 ("Builder opened pull request #N").

## Rules for this stream

- Live journeys cost model tokens: they run before a stable upgrade, never on a pull request.
- A real defect of a live run becomes a synthetic replay in `testdata/journeys/` in the PR that fixes it or, when another thread fixes it, in this stream. No real tenant data in the repository.
- The checks only read a task's history; they never move a task.

## Items

- [x] J1. `test(journey): the task moves as its owner expects` — `internal/observability/journey` checks a task's history: a pull request within the bound after approval, never idle on the factory's turn, no repeated failure or Builder loop, every owner message answered, the pull request named in the thread; replays in `testdata/journeys/` of the stuck large-doc task and the unanswered PR-link question
- [x] J2. `feat(deploy): journeys before each upgrade` — `nightshift eval journeys` on the development stack's sandbox tenant: a large document that ends in a blank line, an owner question in the thread, an Edit on the spec; each task is judged by J1's checks; `deploy/upgrade.sh` fails on a finding; runbook and live check; live check passed 2026-12-03 on 02b6283
- [x] J3. `test(trustedgit): patches survive the round trip` — Diff in the worker, apply in nightshift, for a trailing blank context line, trailing whitespace, no final newline, CRLF, a ~250 KB file, a binary file, a rename, both mode changes, a symlink, a delete and unicode names, plus 30 seeded random edits of the line shapes that broke patches (a manual run against the trimming `Diff` of before #530 failed 5 cases, recorded in #532)
- [ ] J4. `fix(deploy): the check tenant has every role` — source: the Mac upgrade of 2026-12-02, where the check tenant had no Lead provider and journey task #86 waited in `idea` until it was canceled. `deploy/upgrade.sh` refuses a check tenant without a `lead`, `builder` or `verifier` provider before anything starts; the conductor cancels a task no Lead can answer (no role, no provider, only fallback providers) with a card and a `lead.unavailable` event, and escalates a task no Builder can run instead of retrying each tick; merged, live check pending ([`J4-check-tenant-roles.md`](../../live-checks/J4-check-tenant-roles.md))
- [x] J11. `fix(journeys): the run chooses who merges` — source: the Mac upgrade of 2026-12-02 (commit c4d114e), where `large-doc` (task #89) ended in `human_review`: Lead recommends `merge: owner` for docs-only work (N11) and the answer "Do as you recommend" took it, so every docs journey failed and no tag was cut. Each idea and the answer say `Merge: factory`; a spec with `merge: owner` goes back once with that choice; if Lead keeps it, `human_review` stays a finding; T1 in `internal/testing/journeyrun`; live check passed 2026-12-03 in the J2 run (`large-doc` reached `released`, [`J2-journeys-before-upgrade.md`](../../live-checks/J2-journeys-before-upgrade.md))
- [x] J9. `fix(journeys): a stopped journey says why; scripts get no hidden scenarios` — source: the same upgrade, where `spec-edit` (task #91) escalated at acceptance because the preview of a script task can show none of its three hidden scenarios, and the output said only "stopped in escalated". The finding quotes the task's newest card; running a script or a command counts as not checkable in a browser (`internal/control/dispatch/observable.go`), and the role `lead` and skill `hidden-scenarios` give a change with nothing to see on the preview no hidden scenarios; T1; live check passed 2026-12-03 in the J2 run (`spec-edit` reached `released`, [`J2-journeys-before-upgrade.md`](../../live-checks/J2-journeys-before-upgrade.md))
