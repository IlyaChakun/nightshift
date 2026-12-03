# P8 — a protected path stops the task once, with its name

Plan: item P8 in [`docs/plan/phase-6/README.md`](../plan/phase-6/README.md); source: market-brain task #1030 on `factory-stable-2026-11-29.5` (2026-11-29): the Verifier asked Builder to fix links in `AGENTS.md`, every Builder patch was rejected for touching it, and three Continues looped to a spent budget; the pull request stayed a draft. Checked on twins only: `TestAVerifierReturnOnAProtectedPathEscalates`, `TestAVerifierReturnOnOrdinaryFilesGoesToBuilder`, `TestBuilderTouchingAProtectedPathTwiceEscalates`.

Runs on the owner's Mac stable instance, on a tag that holds P8, on `example-solo`.

1. Add a docs task that adds a top-level directory. If the Verifier asks for an `AGENTS.md` change, it is a `warn`, or the task escalates at once with "the Verifier asks for changes to protected paths (AGENTS.md)" and no new Builder job.
2. The Decision needed card names the pull request with "(draft, not yet up for review)".
3. A task whose Builder patch touches `AGENTS.md` twice escalates on the second rejection with "Builder keeps changing protected paths" and the path named.

Not proven on fakes: how a real Verifier follows the `warn` rule, and the real project's `protected` list read through the guard.

Where: model
Status: pending
