package jobserver_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/jobserver"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// TestACompletedJobCallsCompletedOnceItIsInTheBook: the conductor is woken after the result is
// committed, so the pass it starts reads the job as done; a refused complete wakes nothing (T3).
func TestACompletedJobCallsCompletedOnceItIsInTheBook(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	q := bookdb.New(pool)
	task, err := q.CreateTask(t.Context(), bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Wake"})
	if err != nil {
		t.Fatal(err)
	}
	job, err := q.EnqueueJob(t.Context(), bookdb.EnqueueJobParams{
		Tenant: "example-solo", TaskID: task.ID, Role: "lead", Provider: "claude-api", Payload: []byte(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	var stateAtCall, woken string
	s := &jobserver.Server{Pool: pool, WorkerTokenSHA256: jobserver.HashToken(workerToken), Completed: func(tenant string) {
		calls++
		woken = tenant
		jobs, err := q.AllTaskJobs(t.Context(), task.ID)
		if err != nil || len(jobs) != 1 || jobs[0].ID != job.ID {
			t.Errorf("jobs: %+v %v", jobs, err)
			return
		}
		stateAtCall = jobs[0].State
	}}
	h := s.Handler()
	rec := call(t, h, "/jobs/claim", workerToken, jobsapi.ClaimRequest{WorkerID: "w1"})
	var claim jobsapi.ClaimResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &claim); err != nil || claim.JobID == "" {
		t.Fatalf("claim: %s %v", rec.Body, err)
	}
	done := jobsapi.CompleteRequest{ExitReason: "done", Result: json.RawMessage(`{}`), Artifacts: []jobsapi.Artifact{}}
	if rec := call(t, h, "/jobs/"+claim.JobID+"/complete", "wrong-token", done); rec.Code == http.StatusOK {
		t.Fatalf("a complete with a wrong job token was taken: %s", rec.Body)
	}
	if calls != 0 {
		t.Fatalf("a refused complete woke the conductor %d times", calls)
	}
	if rec := call(t, h, "/jobs/"+claim.JobID+"/complete", claim.JobToken, done); rec.Code != http.StatusOK {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body)
	}
	if calls != 1 || stateAtCall != "done" || woken != "example-solo" {
		t.Fatalf("Completed called %d times for %q, job state at the call %q; want once for example-solo, after the job is done", calls, woken, stateAtCall)
	}
}
