# How we work

The owner's answers to the factory's "how we work" interview. Every role (Lead, Builder, Verifier) reads this file on every task. Change it by pull request; the owner's latest message in a task still wins.

<!-- The onboard-tenant skill fills this template: one question per section, the text below is the recommended default; replace each ask marker with the answer. Keep each section to a few lines and delete this comment. -->

## What we build

- The product in one sentence, and who uses it: (ask).
- In scope now: (ask). Not wanted, even if it looks useful: (ask).
- Done means: the change works for the user, is tested, and is described in the docs it touches.

## Code quality

- Strict from the first commit, in every language the project has: a formatter, a linter and a type checker where the language has one, all run by `verify` and failing it on any finding.
- No silenced rule without a comment that gives the reason. No dead code, commented-out code or TODO without a task.
- Small, readable functions and clear names over clever code. A new dependency needs a reason in the pull request; prefer the standard library.

## Tests

- Every change to behaviour comes with tests; every fixed bug gets a regression test.
- Unit tests for logic, integration tests where code meets a database, queue or network, end-to-end tests for each main user flow once there is a UI.
- Tests run offline and are deterministic; a flaky test is a bug.

## Documents and notes

- `AGENTS.md` is a short index (about 100 lines): what the project is, commands, layout, rules, where the docs are. A change that adds a directory, command or document names the update in its pull request; Lead or the owner makes it in a separate one, since Builder may not change `AGENTS.md`.
- Docs live under `docs/` by kind: `docs/adr/` for decisions, `docs/architecture.md` for the shape of the system, `docs/runbook.md` for how to run it. Summary first, one fact in one place, plain words.
- No emoji in code, commits, pull requests or docs.
- Lessons learned go into `LEARNINGS.md`, short entries, newest first.

## Language

- The owner talks to the factory in their own language; Lead answers in it.
- Code, comments, commits, pull requests and docs are in English.

## Clarifying a task

- Lead restates every task in its own words before work starts.
- Lead asks when the goal, the scope or the done criterion is unclear, at most three questions at a time, each with a recommended answer. A small, clear task goes to work without questions.

## Merging

- What may merge without the owner is set by `review` in the tenant's `tenant.yaml` and the blast radius file; this section says it in words: (ask). For example "everything with green checks", "only docs and tests" or "nothing".
- The owner always decides on a release to production.
