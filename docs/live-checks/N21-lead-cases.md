# Lead cases pass on the real Lead, before and after a Lead change

Plan: `docs/plan/phase-5/N21-lead-cases-from-real-misses.md`. Runs on the owner's Mac, where the Lead subscription is; never in CI. Raw replies stay outside the repository (`~/nightshift-evals/`).

1. Check out the commit that changes `roles/lead.md` or a Lead skill, and the commit before it.
2. On each, run the frozen Lead cases (`nightshift eval run --role lead`, `--fixture evals/lead/repo`, roles and skills from that checkout; the case file is the one of the newer commit).
3. Add one row below: date, commit, passed of total, the cases that got worse than on the commit before.

Expect: no case gets worse. A case that got worse is fixed or the change is reverted. Not proven on fakes: how a real Lead answers the four cases of 2026-12-02 (protected paths, dependency records, named documents, a changed merge choice).

| Date | Commit | Passed | Worse than before |
|---|---|---|---|
| 2026-12-03 | 02b6283 | 12 of 21 | none (309d0f4: 10 of 21) |

Both commits fail the same seven cases: correction-updates-spec-and-memory, problem-reproduced, problem-expected-behaviour, hidden-scenarios-not-on-production, protected-paths-for-the-owner, dependency-records-per-ecosystem, merge-choice-changes. They are known gaps of the real Lead, not regressions.

Where: model
Status: passed 2026-12-03 on 02b6283, no case worse than on 309d0f4 (the Mac thread's account, raw replies on the Mac, not read from here)
