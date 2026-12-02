package fake

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// HistoryJob is a scripted job of one attempt of a workflow run. A job a rerun did not run
// again is scripted as the same job with the later attempt and the same Started, as the code
// host returns it.
type HistoryJob struct {
	Name, Conclusion  string
	Attempt           int
	Started, Complete time.Time
}

// HistoryRun is a scripted completed workflow run, at its latest Attempt.
type HistoryRun struct {
	ID       int64
	Workflow string
	Event    string
	Branch   string
	HeadSHA  string
	Attempt  int
	Created  time.Time
	// Open leaves the run in progress: the list of completed runs does not show it.
	Open bool
	Jobs []HistoryJob
}

// AddRun scripts a workflow run of a repository ("owner/name").
func (s *Server) AddRun(repo string, r HistoryRun) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.history == nil {
		s.history = map[string][]HistoryRun{}
	}
	if r.Attempt == 0 {
		r.Attempt = 1
	}
	s.history[repo] = append(s.history[repo], r)
}

// SetDefaultBranch names the default branch of a repository; without it the twin says main.
func (s *Server) SetDefaultBranch(repo, branch string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.defaultBr == nil {
		s.defaultBr = map[string]string{}
	}
	s.defaultBr[repo] = branch
}

func (s *Server) repoDoc(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	repo := r.PathValue("owner") + "/" + r.PathValue("repo")
	b := s.defaultBr[repo]
	if b == "" {
		b = "main"
	}
	reply(w, http.StatusOK, map[string]any{"full_name": repo, "default_branch": b})
}

// historyRuns answers the list of a repository's workflow runs: status=completed and
// created=>time are honored, newest first.
func (s *Server) historyRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var since time.Time
	if c := q.Get("created"); strings.HasPrefix(c, ">") {
		since, _ = time.Parse(time.RFC3339, strings.TrimPrefix(c, ">="))
		if since.IsZero() {
			since, _ = time.Parse(time.RFC3339, strings.TrimPrefix(c, ">"))
		}
	}
	repo := r.PathValue("owner") + "/" + r.PathValue("repo")
	var list []HistoryRun
	for _, run := range s.history[repo] {
		if q.Get("status") == "completed" && run.Open || run.Created.Before(since) {
			continue
		}
		list = append(list, run)
	}
	slices.SortFunc(list, func(a, b HistoryRun) int { return b.Created.Compare(a.Created) })
	docs := []map[string]any{}
	for _, run := range list {
		docs = append(docs, map[string]any{
			"id": run.ID, "name": run.Workflow, "event": run.Event, "head_branch": run.Branch, "head_sha": run.HeadSHA,
			"run_attempt": run.Attempt, "created_at": run.Created.UTC().Format(time.RFC3339), "status": "completed",
		})
	}
	reply(w, http.StatusOK, map[string]any{"total_count": len(docs), "workflow_runs": pageOf(r, docs)})
}

// runJobs answers the jobs of a run, every attempt when filter=all, only the latest otherwise.
func (s *Server) runJobs(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.noActions {
		reply(w, http.StatusForbidden, map[string]string{"message": "Resource not accessible by integration"})
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	docs := []map[string]any{}
	for _, run := range s.history[r.PathValue("owner")+"/"+r.PathValue("repo")] {
		if run.ID != id {
			continue
		}
		for i, j := range run.Jobs {
			if r.URL.Query().Get("filter") != "all" && j.Attempt != run.Attempt {
				continue
			}
			docs = append(docs, map[string]any{
				"id": id*1000 + int64(i), "run_attempt": j.Attempt, "name": j.Name, "status": "completed", "conclusion": j.Conclusion,
				"started_at": j.Started.UTC().Format(time.RFC3339), "completed_at": j.Complete.UTC().Format(time.RFC3339),
			})
		}
	}
	reply(w, http.StatusOK, map[string]any{"total_count": len(docs), "jobs": pageOf(r, docs)})
}
