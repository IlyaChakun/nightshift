package dispatch

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// ruleConflict is the finding of a pull request that conflicts with the base branch.
const ruleConflict = "pr.conflict"

// maxConflictPaths bounds the paths a conflict finding names.
const maxConflictPaths = 20

// backOnConflict sends the task back to Builder when its pull request conflicts with the base
// branch: GitHub then runs no CI on it, and the task would wait in checks with nothing to wait
// for (plan item N27, 2026-12-04: two tasks of one spec wrote the same file, the second pull
// request conflicted after the first merged, and the task sat in checks in silence). The next
// Builder round starts on the current base with the branch's change applied three-way
// (conflictStart), so it sees and resolves the conflict. A change too large to carry escalates
// instead, so no round runs that cannot see the conflict. back is true when the task left checks.
func (c *Conductor) backOnConflict(ctx context.Context, t config.Tenant, task bookdb.BookTask) (back bool, err error) {
	if prNumber(task) == 0 {
		return false, nil
	}
	st, err := c.Forge.PRState(ctx, codehost.PRRef{Repo: task.Repo, Number: prNumber(task), HeadSHA: task.HeadSha.String})
	if err != nil {
		return false, fmt.Errorf("conductor: pull request of task %d: %w", task.ID, err)
	}
	// A head that moved is someone else's push: the checks of that head decide, not this one.
	if !st.Conflicting || st.State != "open" || st.Ref.HeadSHA != task.HeadSha.String {
		return false, nil
	}
	mirror, err := c.mirror(ctx, task.Repo)
	if err != nil {
		return false, err
	}
	patch, both, err := c.Git.BranchChange(ctx, mirror, c.base(), branchOf(task))
	if err != nil {
		return false, fmt.Errorf("conductor: change of task %d: %w", task.ID, err)
	}
	if len(patch) == 0 || len(patch) > maxKeptPatch {
		return true, c.escalateTask(ctx, t, task, flow.Escalate, fmt.Sprintf(
			"the pull request conflicts with %s and its change (%d bytes) cannot be carried onto the current %s for Builder; resolve the conflict on the branch, then Continue", c.base(), len(patch), c.base()))
	}
	msg := fmt.Sprintf("The pull request conflicts with %s, so CI does not run on it. This round starts on the current %s with the task's change applied; where both changed the same lines, git left conflict markers (<<<<<<<, =======, >>>>>>>). Resolve each conflict so that both the change on %s and this task's change hold, remove every marker, and run the checks.", c.base(), c.base(), c.base())
	if len(both) > 0 {
		if len(both) > maxConflictPaths {
			both = append(both[:maxConflictPaths], "…")
		}
		msg += " Files both sides changed: " + strings.Join(both, ", ") + "."
	}
	q := bookdb.New(c.Pool)
	fingerprint := ruleConflict + ":" + task.HeadSha.String
	// A tick that wrote the finding and lost the move writes it once.
	if !c.hasOpenFinding(ctx, task, func(f bookdb.BookFindingState) bool { return f.Fingerprint == fingerprint }) {
		if _, err := q.AddFinding(ctx, bookdb.AddFindingParams{
			Tenant: task.Tenant, TaskID: task.ID, RuleID: ruleConflict, Category: "code",
			Severity: "block", LayerCaught: "L3", Message: msg, Fingerprint: fingerprint,
		}); err != nil {
			return false, fmt.Errorf("conductor: %w", err)
		}
	}
	moved, err := c.move(ctx, t, task, flow.Findings, "")
	if err != nil {
		return false, err
	}
	return true, c.building(ctx, t, moved)
}

// conflictNote tells Builder where a round after a conflict starts.
const conflictNote = "\n\nYour worktree starts on the current base branch with this task's earlier change applied three-way. Files with conflict markers need you: resolve them first (`git diff --name-only --diff-filter=U` lists the ones git could not merge)."

// conflictStart moves the job onto the current base, with the branch's change (or work kept
// from an earlier conflict round) as the start patch, while a conflict finding of the task is
// unresolved; it returns the prompt line that says so. The push of that round replaces the branch with one commit on the current base, so
// no commit of the branch is lost: its change is in the patch.
func (c *Conductor) conflictStart(ctx context.Context, mirror string, task bookdb.BookTask, base string, job *jobsapi.Job) string {
	if prNumber(task) == 0 || !c.hasOpenConflict(ctx, task) {
		return ""
	}
	patch, _, err := c.Git.BranchChange(ctx, mirror, c.base(), branchOf(task))
	if err != nil || len(patch) == 0 || len(patch) > maxKeptPatch {
		c.log().WarnContext(ctx, "conflict round starts on the branch: its change cannot be carried", "task", task.ID, "bytes", len(patch), "error", err)
		return ""
	}
	job.BaseSHA, job.StartPatch = base, patch
	// Work an earlier conflict round kept, perhaps on an older base, carries its resolution: it
	// replaces the branch's raw change and applies three-way on the current base too.
	if kept, _, ok := c.keptWork(ctx, task); ok {
		job.StartPatch = kept
		return keptNote
	}
	return conflictNote
}

// hasOpenConflict reports whether a conflict finding of the task is still unresolved.
func (c *Conductor) hasOpenConflict(ctx context.Context, task bookdb.BookTask) bool {
	return c.hasOpenFinding(ctx, task, func(f bookdb.BookFindingState) bool { return f.RuleID == ruleConflict })
}

// hasOpenFinding reports whether an unresolved finding of the task matches. A book that cannot
// be read counts as none, and the log says so.
func (c *Conductor) hasOpenFinding(ctx context.Context, task bookdb.BookTask, match func(bookdb.BookFindingState) bool) bool {
	all, err := bookdb.New(c.Pool).ListTaskFindings(ctx, task.ID)
	if err != nil {
		c.log().WarnContext(ctx, "findings not read", "task", task.ID, "error", err)
		return false
	}
	return slices.ContainsFunc(all, func(f bookdb.BookFindingState) bool {
		return (f.Status == "open" || f.Status == "handed_off") && match(f)
	})
}

// ruleMarkers is the finding of a patch that adds conflict markers.
const ruleMarkers = "patch.conflict_markers"

// conflictMarkers lists the files to which the patch adds a line that starts a conflict side
// ("<<<<<<< " or ">>>>>>> "), each once. A round after a conflict that missed one would
// otherwise push the markers.
func conflictMarkers(patch []byte) []string {
	var files []string
	file := ""
	for line := range strings.Lines(string(patch)) {
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(line, "+++ "), "b/")
		case strings.HasPrefix(line, "+<<<<<<< "), strings.HasPrefix(line, "+>>>>>>> "),
			line == "+<<<<<<<", line == "+>>>>>>>":
			if !slices.Contains(files, file) {
				files = append(files, file)
			}
		}
	}
	return files
}

// flagMarkers records a finding of the job when its patch adds conflict markers, naming the
// files, so the patch goes back to Builder like any blocking finding and nothing is pushed. A
// repeated consumption of the job records it once.
func (c *Conductor) flagMarkers(ctx context.Context, task bookdb.BookTask, job bookdb.BookJob) error {
	patch, err := c.patchOf(ctx, job)
	files := conflictMarkers(patch)
	if err != nil || len(files) == 0 {
		return nil //nolint:nilerr // a patch that cannot be read is the push's to report
	}
	if len(files) > maxConflictPaths {
		files = append(files[:maxConflictPaths], "…")
	}
	fingerprint := ruleMarkers + ":" + strings.Join(files, ",")
	jobID := pgtype.Int8{Int64: job.ID, Valid: true}
	if c.hasOpenFinding(ctx, task, func(f bookdb.BookFindingState) bool { return f.Fingerprint == fingerprint && f.JobID == jobID }) {
		return nil
	}
	if _, err := bookdb.New(c.Pool).AddFinding(ctx, bookdb.AddFindingParams{
		Tenant: task.Tenant, TaskID: task.ID, JobID: jobID, RuleID: ruleMarkers, Category: "code",
		Severity: "block", LayerCaught: "L2", Message: "The patch still has conflict markers (<<<<<<< or >>>>>>>) in: " + strings.Join(files, ", ") + ". Resolve each conflict and remove every marker.",
		Fingerprint: fingerprint,
	}); err != nil {
		return fmt.Errorf("conductor: %w", err)
	}
	return nil
}
