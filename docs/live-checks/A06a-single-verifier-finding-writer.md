# Check a Verifier finding after job completion and dispatch

Where: ci
Status: passed 2026-12-03 in CI (job `stack`, A06a checks, PR #603): a Verifier return with one blocking finding (rule `a06a.demo`, path, lines 1 to 2, fingerprint) left one finding row with those fields right after job completion and the same single row after dispatch; the next Builder job carried the finding. Not covered: a real Verifier model producing the finding.

Source: [A06a](../plan/mvp-followups/A06a-single-verifier-finding-writer.md) and [audit #337](https://github.com/IlyaChakun/nightshift/pull/337).

On an isolated staging tenant, run a Verifier review that returns one blocking finding with a rule, path, line range and fingerprint. Compare the finding rows for that job after completion and after dispatch. Expect one row with the same fields and one finding in the next Builder job.
