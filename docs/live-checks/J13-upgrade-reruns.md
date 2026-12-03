# An upgrade reruns on the same commit, past leftover tasks

Plan: `docs/plan/journeys/J13-upgrade-reruns.md`; source: the Mac upgrades of 2026-12-02. Runs on the owner's Mac, with `deploy/upgrade.sh` of a commit that holds J13.

1. Run `deploy/upgrade.sh --check-only` on that commit, with the development book as the earlier runs left it.
2. Run it again on the same commit.

Expect: step 1 prints the step "earlier tasks of the development book" and names the old smoke tasks as left out, and its log step finds no errors of theirs (if one still shows, note its log line: it carries no task id); both runs pass the journeys, whose task titles carry `<commit>-<MMDDhhmmss>`, and no journey task is canceled as a duplicate. Not proven on fakes: the real development book, the real log lines and Lead's duplicate check.

Run 2026-12-03, by the Mac thread's account on `factory-stable-2026-12-03` (02b6283), not read from here (no evidence path reported): step 1 passed (the leftover development tasks were named and left out, journey titles carried the run's time). Not run: step 2, a second run on the same commit.

Where: stack
Status: pending
