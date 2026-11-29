# Stream — Real-life journeys before each upgrade

Owned by the session working on this stream; another session proposes an item as a new file here. Rules and limits: `docs/plan.md`. Source: the owner, 2026-11-29, who approved the coordinator's proposal: unit and scenario tests check each part alone, while the defects of the first real tenant came from the joins and from real data. A 180 KB patch ending in a blank context line never applied and its task sat in `building` with no word in Slack; an owner question got no answer; the thread never named the pull request.

Done when: every item below is merged with its test, `deploy/upgrade.sh` runs the journeys before it tags a release, and one upgrade on the owner's Mac ran them green (live check `docs/live-checks/J2-journeys-before-upgrade.md`).

## Status

- Last done: J2, `nightshift eval journeys` inside `deploy/upgrade.sh` (merged, live check pending); J3, the patch round trip (#532); J1 (#531).
- Next: the live check of J2 at the next upgrade on the owner's Mac (`docs/live-checks/J2-journeys-before-upgrade.md`); then the stream is done.
- Open: none. `pr_in_thread` matches the thread note of #529 ("Builder opened pull request #N").

## Rules for this stream

- Live journeys cost model tokens: they run before a stable upgrade, never on a pull request.
- A real defect of a live run becomes a synthetic replay in `testdata/journeys/` in the PR that fixes it or, when another thread fixes it, in this stream. No real tenant data in the repository.
- The checks only read a task's history; they never move a task.

## Items

- [x] J1. `test(journey): the task moves as its owner expects` — `internal/observability/journey` checks a task's history: a pull request within the bound after approval, never idle on the factory's turn, no repeated failure or Builder loop, every owner message answered, the pull request named in the thread; replays in `testdata/journeys/` of the stuck large-doc task and the unanswered PR-link question
- [ ] J2. `feat(deploy): journeys before each upgrade` — `nightshift eval journeys` on the development stack's sandbox tenant: a large document that ends in a blank line, an owner question in the thread, an Edit on the spec; each task is judged by J1's checks; `deploy/upgrade.sh` fails on a finding; runbook and live check; merged, live check pending
- [x] J3. `test(trustedgit): patches survive the round trip` — Diff in the worker, apply in nightshift, for a trailing blank context line, trailing whitespace, no final newline, CRLF, a ~250 KB file, a binary file, a rename, both mode changes, a symlink, a delete and unicode names, plus 30 seeded random edits of the line shapes that broke patches (a manual run against the trimming `Diff` of before #530 failed 5 cases, recorded in #532)
