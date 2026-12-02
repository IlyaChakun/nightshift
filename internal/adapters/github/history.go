package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/codehost"
)

var _ codehost.CIHistory = (*Client)(nil)

// maxHistoryName bounds a workflow or job name: it is the tenant's text, kept as data.
const maxHistoryName = 200

type historyRunDoc struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Event      string    `json:"event"`
	HeadBranch string    `json:"head_branch"`
	HeadSHA    string    `json:"head_sha"`
	Attempt    int       `json:"run_attempt"`
	CreatedAt  time.Time `json:"created_at"`
}

// CompletedRuns lists the completed workflow runs created at or after since, newest first, at
// most limit. A pull request run is never on the default branch, whatever its head branch is called: a fork's branch may be named like it. The list needs the Actions read right; without it the error says so and the caller
// shows the repository as unknown, not as one without runs.
func (c *Client) CompletedRuns(ctx context.Context, repo string, since time.Time, limit int) ([]codehost.WorkflowRun, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	var doc struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := c.do(ctx, http.MethodGet, base, nil, &doc); err != nil {
		return nil, err
	}
	path := base + "/actions/runs?status=completed&"
	if !since.IsZero() {
		path += "created=" + url.QueryEscape(">="+since.UTC().Format(time.RFC3339)) + "&"
	}
	var out []codehost.WorkflowRun
	for page := 1; page <= maxRunPages && len(out) < limit; page++ {
		var list struct {
			Runs []historyRunDoc `json:"workflow_runs"`
		}
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("%sper_page=%d&page=%d", path, runPage, page), nil, &list); err != nil {
			return nil, err
		}
		for _, r := range list.Runs {
			if len(out) == limit {
				break
			}
			out = append(out, codehost.WorkflowRun{
				ID: r.ID, Workflow: bound(r.Name), Event: bound(r.Event), Branch: bound(r.HeadBranch),
				OnDefault: doc.DefaultBranch != "" && r.HeadBranch == doc.DefaultBranch && !strings.HasPrefix(r.Event, "pull_request"),
				HeadSHA:   r.HeadSHA, Attempt: max1(r.Attempt), CreatedAt: r.CreatedAt,
			})
		}
		if len(list.Runs) < runPage {
			break
		}
	}
	return out, nil
}

// RunJobs lists the jobs of every attempt that ran to an end, oldest attempt first. A job a
// rerun did not run again comes back as a copy with the same start; only its first attempt is
// returned. A skipped job has no duration and is left out.
func (c *Client) RunJobs(ctx context.Context, repo string, runID int64) ([]codehost.JobAttempt, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	type jobDoc struct {
		ID          int64      `json:"id"`
		Attempt     int        `json:"run_attempt"`
		Name        string     `json:"name"`
		Conclusion  string     `json:"conclusion"`
		StartedAt   *time.Time `json:"started_at"`
		CompletedAt *time.Time `json:"completed_at"`
	}
	var docs []jobDoc
	for page := 1; page <= maxRunPages; page++ {
		var list struct {
			Jobs []jobDoc `json:"jobs"`
		}
		path := fmt.Sprintf("%s/actions/runs/%d/jobs?filter=all&per_page=%d&page=%d", base, runID, runPage, page)
		if err := c.do(ctx, http.MethodGet, path, nil, &list); err != nil {
			return nil, err
		}
		docs = append(docs, list.Jobs...)
		if len(list.Jobs) < runPage {
			break
		}
	}
	slices.SortStableFunc(docs, func(a, b jobDoc) int { return a.Attempt - b.Attempt })
	type key struct {
		name  string
		start time.Time
	}
	seen := map[key]bool{}
	var out []codehost.JobAttempt
	for _, d := range docs {
		if d.StartedAt == nil || d.CompletedAt == nil || d.Conclusion == "" || d.Conclusion == "skipped" {
			continue
		}
		k := key{d.Name, *d.StartedAt}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, codehost.JobAttempt{
			ID: d.ID, Attempt: max1(d.Attempt), Name: bound(d.Name), Conclusion: bound(d.Conclusion),
			StartedAt: *d.StartedAt, CompletedAt: *d.CompletedAt,
		})
	}
	return out, nil
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

// clip bounds a tenant-supplied name.
func bound(s string) string {
	if r := []rune(s); len(r) > maxHistoryName {
		return string(r[:maxHistoryName])
	}
	return s
}
