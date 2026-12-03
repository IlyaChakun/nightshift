# The digest gives plain health reasons, counts the Verifier's review and names every open plan part

Plan item V6 of `docs/plan/mvp-validation/`; design: `docs/design/11-observability.md` (the digest).

Failed run, 2026-11-29 on `factory-stable-2026-11-28.9` (1e1e442), by the Mac thread's account, evidence `~/nightshift-evals/2026-11-29/` on the Mac, not read here. Three defects in `nightshift digest example-solo`:

- "Factory health" showed GitHub's raw 403 JSON for code scanning. Fix: one plain reason per repository (`github.Error.Reason`: "code scanning is not enabled on this repository" or "the token has no code-scanning access", from GitHub's message), any other reason cut to one line.
- "Code without a recorded independent review" listed factory pull requests the Verifier had reviewed (sandbox #58, #54), and the conclusion counted 18. Fix: a pull request counts as the factory's own work once its task is past the Verifier's review (not escalated, canceled or rejected), in any later state, and so does a released one that a rollback took from its task (event `pr.reverted`, new) and a revert the factory opened; repository names match in any case (`FactoryPullRequests`, `factoryKey`). Pull requests released and reverted before this fix lost their number from the book and still show as unreviewed. Which cause hit #58 and #54 was not read from the book (inferred).
- "Plan" left out Phase 6, whose `README.md` had no checklist, and hid four files behind "4 more". Fix: phase 6 has a checklist, and the block names up to 12 open plan files.

Run `nightshift digest <tenant> --send` on the stable instance after an upgrade to the merge commit, for a tenant with a repository whose code scanning is off and whose window holds factory pull requests. Expected:

- the health line reads `code-scanning alerts: unknown (<owner>/<repo>: code scanning is not enabled on this repository)`, with no `{` in it;
- no pull request of a factory task is under "Code without a recorded independent review", and the conclusion's count matches that list;
- "Plan" names Phase 6 and every other open plan file, with no "more plan files" line.

Run 2026-11-29 on 0b58ea2, by the coordinator's account: Plan and the health line passed, but the line said "the token has no code-scanning access" where the sandbox repository has code scanning off (fixed in #499). Sandbox #54 and #58 still show as unreviewed, a known limit: they were most likely reverted before `pr.reverted` existed, and the book keeps no other record of their number.

Run 2026-11-29 09:41 UTC on 5c33066 (`factory-stable-2026-11-29.2`), by the Mac thread's account (`~/nightshift-evals/2026-11-29/digest3-checks.txt` on the Mac, not read here): outbox rows 112 and 113 sent; the health line and Plan are correct. The same limit holds: sandbox pull requests reverted before `pr.reverted` existed still show as unreviewed.

Where: outside
Status: passed 2026-11-29. The health line and Plan are correct, and the owner said the digest reads well (13:44 UTC).
