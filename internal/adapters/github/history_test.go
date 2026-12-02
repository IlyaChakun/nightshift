package github_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func TestCompletedRunsAreNewestFirstAndSinceIsHonored(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	srv.AddRun(repo, fake.HistoryRun{ID: 1, Workflow: "verify", Event: "push", Branch: "main", Created: t0})
	srv.AddRun(repo, fake.HistoryRun{ID: 2, Workflow: "verify", Event: "pull_request", Branch: "feat/x", Created: t0.Add(time.Hour)})
	srv.AddRun(repo, fake.HistoryRun{ID: 3, Workflow: "verify", Event: "push", Branch: "main", Created: t0.Add(2 * time.Hour), Open: true})
	runs, err := c.CompletedRuns(t.Context(), repo, time.Time{}, 10)
	if err != nil || len(runs) != 2 || runs[0].ID != 2 || runs[1].ID != 1 {
		t.Fatalf("runs = %+v, %v; want 2 then 1, the open run left out", runs, err)
	}
	if runs[0].OnDefault || !runs[1].OnDefault {
		t.Errorf("on default = %v, %v; want false for the pull request branch, true for main", runs[0].OnDefault, runs[1].OnDefault)
	}
	runs, err = c.CompletedRuns(t.Context(), repo, t0.Add(30*time.Minute), 10)
	if err != nil || len(runs) != 1 || runs[0].ID != 2 {
		t.Fatalf("since: %+v, %v", runs, err)
	}
	if runs, err = c.CompletedRuns(t.Context(), repo, time.Time{}, 1); err != nil || len(runs) != 1 || runs[0].ID != 2 {
		t.Fatalf("limit: %+v, %v", runs, err)
	}
}

func TestRunsArePagedPastOnePage(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	for i := range 130 {
		srv.AddRun(repo, fake.HistoryRun{ID: int64(i + 1), Workflow: "verify", Event: "push", Branch: "main", Created: t0.Add(time.Duration(i) * time.Minute)})
	}
	runs, err := c.CompletedRuns(t.Context(), repo, time.Time{}, 500)
	if err != nil || len(runs) != 130 {
		t.Fatalf("got %d runs, %v; want 130", len(runs), err)
	}
}

func TestRunJobsKeepsAJobTheRerunCopiedOnce(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	lintStart := t0.Add(time.Minute)
	testStart := t0.Add(2 * time.Minute)
	srv.AddRun(repo, fake.HistoryRun{ID: 7, Workflow: "verify", Event: "pull_request", Branch: "feat/x", Created: t0, Attempt: 2, Jobs: []fake.HistoryJob{
		{Name: "lint", Conclusion: "success", Attempt: 1, Started: lintStart, Complete: lintStart.Add(60 * time.Second)},
		{Name: "test", Conclusion: "failure", Attempt: 1, Started: testStart, Complete: testStart.Add(140 * time.Second)},
		{Name: "docs", Conclusion: "skipped", Attempt: 1, Started: testStart, Complete: testStart},
		// the rerun ran only test again; lint comes back as a copy with the same start
		{Name: "lint", Conclusion: "success", Attempt: 2, Started: lintStart, Complete: lintStart.Add(60 * time.Second)},
		{Name: "test", Conclusion: "success", Attempt: 2, Started: testStart.Add(10 * time.Minute), Complete: testStart.Add(10*time.Minute + 150*time.Second)},
	}})
	jobs, err := c.RunJobs(t.Context(), repo, 7)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, j := range jobs {
		got = append(got, j.Name+"/"+j.Conclusion+"/"+strconv.Itoa(j.Attempt))
	}
	if want := "lint/success/1 test/failure/1 test/success/2"; strings.Join(got, " ") != want {
		t.Errorf("jobs = %q; want %q (lint once under its first attempt, no skipped job)", strings.Join(got, " "), want)
	}
}

func TestHistoryWithoutActionsRightIsAnError(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	srv.AddRun(repo, fake.HistoryRun{ID: 1, Workflow: "verify", Event: "push", Branch: "main", Created: t0})
	srv.ForbidActions()
	if runs, err := c.CompletedRuns(t.Context(), repo, time.Time{}, 10); err == nil {
		t.Fatalf("a repository whose runs cannot be read gave %+v and no error", runs)
	}
	if _, err := c.RunJobs(t.Context(), repo, 1); err == nil {
		t.Fatal("jobs of an unreadable repository gave no error")
	}
}

func TestHistoryNamesAreBounded(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	long := strings.Repeat("x", 500)
	srv.AddRun(repo, fake.HistoryRun{ID: 1, Workflow: long, Event: "push", Branch: "main", Created: t0, Jobs: []fake.HistoryJob{
		{Name: long, Conclusion: "success", Attempt: 1, Started: t0, Complete: t0.Add(time.Second)},
	}})
	runs, err := c.CompletedRuns(t.Context(), repo, time.Time{}, 10)
	if err != nil || len(runs[0].Workflow) != 200 {
		t.Fatalf("workflow name %d long, %v; want 200", len(runs[0].Workflow), err)
	}
	jobs, _ := c.RunJobs(t.Context(), repo, 1)
	if len(jobs) != 1 || len(jobs[0].Name) != 200 {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestForkPullRequestNamedMainIsNotOnTheDefaultBranch(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	srv.AddRun(repo, fake.HistoryRun{ID: 1, Workflow: "verify", Event: "pull_request", Branch: "main", Created: t0})
	runs, err := c.CompletedRuns(t.Context(), repo, time.Time{}, 10)
	if err != nil || len(runs) != 1 || runs[0].OnDefault {
		t.Fatalf("runs = %+v, %v; a pull request run from a branch called main is not on the default branch", runs, err)
	}
}
