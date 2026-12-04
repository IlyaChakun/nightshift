# A Builder patch applies as written, or the task escalates

State: open

Source: a live task on the owner's stable instance, 2026-11-29: it sat in `building` with no pull request while the conductor logged "corrupt patch" on every tick (87 errors in 25 minutes, by the Mac thread's account). Coordinator's brief of the same day.

Built:

- `gitops.Diff` returns git's bytes untrimmed. Trimming cut a last context line that was blank or ended in spaces, so `git apply` refused the last hunk. Test: `internal/execution/gitops/diff_test.go`, four last-line shapes, each applied with `git apply --check`.
- `trustedgit.ApplyPatch` wraps a patch git refuses (its own words about the patch, not a killed process or a full disk) in `ErrPatchDoesNotApply`. The conductor records `patch.rejected` and escalates the task as `job_failed` at once, with git's message on the Decision needed card; Continue runs Builder again. The same bytes on the same base fail every time, so a retry only held the tenant's slot. Test: `internal/control/dispatch/patchapply_integration_test.go`.

Check: the [live check](../../live-checks/R3-patch-apply.md).
