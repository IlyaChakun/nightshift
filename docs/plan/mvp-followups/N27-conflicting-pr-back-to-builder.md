# N27. A pull request that conflicts with main goes back to Builder

State: open

Source: market-brain task #1068, 2026-12-04 (defect log of the market-brain thread). The spec of task 1066 split into T-1 (1066) and T-2 (1068) with no dependency between them, and both wrote `docs/protected-changes/mvp-fixes-1.md`. T-2's Builder started at 00:17:45 UTC, when T-1 reached `ready` and freed the slot; T-1's PR #52 merged at 00:17:54. T-2's PR #53 then conflicted with main, GitHub ran no CI on it, and the task waited in `checks` with nothing to wait for. N25 did not cover it: it moves kept work onto the current base only before a pull request exists.

Built, live check pending.

- In `checks` the conductor reads the pull request on every tick. When the code host says it conflicts with the base (GitHub `mergeable: false` or `mergeable_state: dirty`; a draft may say `draft`) and the head is still the task's, it records a `pr.conflict` finding (L3) that names the files both sides changed, and sends the task back to Builder, whatever other checks reported on that head.
- That Builder round starts on the current base with the branch's change (diff from the merge base) as its start patch, or with the work an earlier conflict round kept, even when main moved again since. The runner applies it three-way when a plain apply fails, so git merges what it can and leaves conflict markers where both changed the same lines; the prompt tells Builder to resolve them.
- A patch that still adds a marker line (starting with `<<<<<<<` or `>>>>>>>` and a space) is not pushed: it goes back to Builder with a `patch.conflict_markers` finding that names the files, and its work is kept.
- The round's push replaces the branch with one commit on the current base and resolves both findings. The code host then decides again on the new head.
- A change too large to carry (over the 1 MiB kept-work cap) escalates instead, so no round runs that cannot see the conflict.
- The 30-minute "CI did not start" card stays for a pull request that does not conflict.

Not covered: a change on a protected path that reached the branch from outside the factory makes the whole-branch patch fail the push guard, and the task escalates. Two tasks of one spec that write one file still run in parallel when the spec declares no dependency.

Check: T4 `TestAConflictingPullRequestGoesBackToBuilderOnTheCurrentMain` (`internal/control/dispatch/conflict_integration_test.go`, fails without the fix), `TestAConflictAfterCIReportedGoesBackToBuilder`, `TestConflictMarkersGoBackAndKeptWorkFollowsMain`, `TestAConflictTooLargeToCarryEscalates` (same file), T1 `TestBranchChangeMovesOntoTheCurrentBase` (`internal/control/trustedgit/trustedgit_test.go`). Live check: [`N27-conflicting-pr-back-to-builder.md`](../../live-checks/N27-conflicting-pr-back-to-builder.md).
