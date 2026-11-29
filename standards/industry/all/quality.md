# Quality bar for any language

The bar holds from the first commit, whether or not the factory has a stack pack for the language.
A stack pack (`stacks/<name>/`) adds its tools; without one, the task that adds the language
chooses them.

## The first task that adds a language

1. Picks the language's standard formatter, linter, type checker (if any) and test runner, with
   versions pinned (`mise.toml` or the language's lock file).
2. Adds them to the one `verify` command, so CI and every agent run the same checks.
3. Configures the linter strictly: warnings fail, and a silenced rule has a comment with its reason.
4. Adds one test that runs, so the test runner is proven to work.
5. Names the commands in `AGENTS.md`.

## Every change

- Tests with the change; a fixed bug gets a regression test.
- No dead or commented-out code, no TODO without a task.
- A new dependency has a reason in the pull request.
- The project's own `docs/how-we-work.md` may set a stricter bar; a weaker one needs the owner.
