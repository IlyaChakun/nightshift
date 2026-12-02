# Lead cases pass on the real Lead, before and after a Lead change

Plan: `docs/plan/phase-5/N21-lead-cases-from-real-misses.md`. Runs on the owner's Mac, where the Lead subscription is; never in CI. Raw replies stay outside the repository (`~/nightshift-evals/`).

1. Check out the commit that changes `roles/lead.md` or a Lead skill, and the commit before it.
2. On each, run the frozen Lead cases (`nightshift eval run --role lead`, `--fixture evals/lead/repo`, roles and skills from that checkout; the case file is the one of the newer commit).
3. Add one row below: date, commit, passed of total, the cases that got worse than on the commit before.

Expect: no case gets worse. A case that got worse is fixed or the change is reverted. Not proven on fakes: how a real Lead answers the four cases of 2026-12-02 (protected paths, dependency records, named documents, a changed merge choice).

| Date | Commit | Passed | Worse than before |
|---|---|---|---|

Status: pending
