# An upgrade reruns on the same commit, past leftover tasks

Plan: `docs/plan/journeys/J13-upgrade-reruns.md`; source: the Mac upgrades of 2026-12-02. Runs on the owner's Mac, with `deploy/upgrade.sh` of a commit that holds J13.

1. Run `deploy/upgrade.sh --check-only` on that commit, with the development book as the earlier runs left it.
2. Run it again on the same commit.

Expect: step 1 prints the step "cancel the tasks earlier runs left open", cancels the old smoke tasks (or names each one it could not cancel), and its log step finds no errors of theirs; both runs pass the journeys, whose task titles carry `<commit>-<MMDDhhmm>`, and no journey task is canceled as a duplicate. Not proven on fakes: the real development book, the real log lines and Lead's duplicate check.

Status: pending
