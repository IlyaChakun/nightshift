# The digest gives plain health reasons, counts the Verifier's review and names every open plan part

Plan item V6 of `docs/plan/mvp-validation/`; design: `docs/design/11-observability.md` (the digest).

Failed run, 2026-11-29 on `factory-stable-2026-11-28.9` (1e1e442), by the Mac thread's account, evidence `~/nightshift-evals/2026-11-29/` on the Mac, not read here. Three defects in `nightshift digest example-solo`:

- "Factory health" showed GitHub's raw 403 JSON for code scanning. Fix: one plain reason per repository (`github.Error.Reason`, for example "the token has no code-scanning access"), any other reason cut to one line.
- "Code without a recorded independent review" listed factory pull requests the Verifier had reviewed (sandbox #58, #54), and the conclusion counted 18. Fix: every pull request of a task counts as the factory's own work whatever the task's state now, a revert the factory opened too, and repository names match in any case (`FactoryPullRequests`, `factoryKey`). Which of the causes hit #58 and #54 was not read from the book (inferred).
- "Plan" left out Phase 6, whose `README.md` had no checklist, and hid four files behind "4 more". Fix: phase 6 has a checklist, and the block names up to 12 open plan files.

Run `nightshift digest <tenant> --send` on the stable instance after an upgrade to the merge commit, for a tenant whose token cannot read code scanning and whose window holds factory pull requests. Expected:

- the health line reads `code-scanning alerts: unknown (<owner>/<repo>: the token has no code-scanning access)`, with no `{` in it;
- no pull request of a factory task is under "Code without a recorded independent review", and the conclusion's count matches that list;
- "Plan" names Phase 6 and every other open plan file, with no "more plan files" line.

Status: pending
