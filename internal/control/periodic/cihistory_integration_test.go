package periodic_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/control/periodic"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// ciSource is a scripted code host: runs by repository, jobs by run, and a count of the calls.
type ciSource struct {
	mu       sync.Mutex
	runs     map[string][]codehost.WorkflowRun
	jobs     map[int64][]codehost.JobAttempt
	fail     map[string]error
	jobCalls []int64
	badRun   int64
	done     chan struct{}
}

func (s *ciSource) CompletedRuns(_ context.Context, repo string, since time.Time, limit int) ([]codehost.WorkflowRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil {
		defer func() { s.done <- struct{}{} }()
	}
	if err := s.fail[repo]; err != nil {
		return nil, err
	}
	var out []codehost.WorkflowRun
	for _, r := range slices.Backward(s.runs[repo]) { // newest first
		if !r.CreatedAt.Before(since) && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *ciSource) RunJobs(_ context.Context, _ string, id int64) ([]codehost.JobAttempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobCalls = append(s.jobCalls, id)
	if id == s.badRun {
		return nil, errors.New("github: 502")
	}
	return s.jobs[id], nil
}

func (s *ciSource) add(repo string, id int64, created time.Time, jobs ...codehost.JobAttempt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs == nil {
		s.runs, s.jobs = map[string][]codehost.WorkflowRun{}, map[int64][]codehost.JobAttempt{}
	}
	for i := range jobs {
		jobs[i].ID = id*100 + int64(i)
	}
	s.runs[repo] = append(s.runs[repo], codehost.WorkflowRun{ID: id, Workflow: "verify", Event: "pull_request", Branch: "feat/x", HeadSHA: "abc", Attempt: 1, CreatedAt: created})
	s.jobs[id] = jobs
}

func (s *ciSource) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.jobCalls)
}

func ciJob(name, conclusion string, start time.Time, secs int) codehost.JobAttempt {
	return codehost.JobAttempt{Attempt: 1, Name: name, Conclusion: conclusion, StartedAt: start, CompletedAt: start.Add(time.Duration(secs) * time.Second)}
}

func countRows(t *testing.T, db *pgtest.DB, table string) int {
	t.Helper()
	var n int
	if err := db.Owner.QueryRow("SELECT count(*) FROM book." + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

var ciNow = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func TestCIHistoryFirstReadNextReadAndRestart(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	repo := "example-owner/example-solo"
	src := &ciSource{}
	// 130 runs an hour apart, two jobs each.
	for i := range 130 {
		at := ciNow.Add(-time.Duration(130-i) * time.Hour)
		src.add(repo, int64(i+1), at, ciJob("lint", "success", at, 60), ciJob("test", "success", at, 120))
	}
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	if err := h.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, db, "ci_runs"); got != 100 {
		t.Fatalf("the first read took %d runs, want the 100 newest", got)
	}
	if got := countRows(t, db, "ci_jobs"); got != 200 {
		t.Fatalf("the first read stored %d jobs, want 200", got)
	}

	// A read right after reads nothing again: 3 new runs cost 3 job calls.
	before := src.calls()
	for i := range 3 {
		at := ciNow.Add(time.Duration(i+1) * time.Minute)
		src.add(repo, int64(200+i), at, ciJob("lint", "success", at, 60))
	}
	if err := h.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	if got := src.calls() - before; got != 3 {
		t.Fatalf("the next read made %d job calls, want 3: known runs are not read again", got)
	}

	// A restart in between: a new reader continues from the book, not from memory.
	before = src.calls()
	restarted := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	if err := restarted.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	if got := src.calls() - before; got != 0 {
		t.Fatalf("after a restart %d runs were read again, want 0", got)
	}
	if got := countRows(t, db, "ci_runs"); got != 103 {
		t.Fatalf("ci_runs = %d, want 103", got)
	}
}

func TestCIHistoryReadsAtMost30RunsAfterTheFirstAndOldestFirst(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	repo := "example-owner/example-solo"
	src := &ciSource{}
	src.add(repo, 1, ciNow.Add(-2*time.Hour), ciJob("test", "success", ciNow.Add(-2*time.Hour), 60))
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	if err := h.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	for i := range 70 { // a busy night: 70 runs while the reader slept
		at := ciNow.Add(-time.Hour + time.Duration(i)*time.Minute)
		src.add(repo, int64(100+i), at, ciJob("test", "success", at, 60))
	}
	if err := h.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, db, "ci_runs"); got != 31 {
		t.Fatalf("after one more read ci_runs = %d, want 1 + 30", got)
	}
	var newest time.Time
	if err := db.Owner.QueryRow("SELECT max(run_created_at) FROM book.ci_runs").Scan(&newest); err != nil || !newest.Equal(ciNow.Add(-time.Hour+29*time.Minute)) {
		t.Fatalf("newest stored run %v, %v: the oldest 30 are read first", newest, err)
	}
	for range 2 {
		if err := h.Collect(t.Context(), tenant); err != nil {
			t.Fatal(err)
		}
	}
	if got := countRows(t, db, "ci_runs"); got != 71 {
		t.Fatalf("after the backlog drained ci_runs = %d, want 71", got)
	}
}

func TestCIHistoryRerunIsReadAgainAndACopiedJobIsStoredOnce(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	repo := "example-owner/example-solo"
	src := &ciSource{}
	start := ciNow.Add(-time.Hour)
	src.add(repo, 5, start, ciJob("lint", "success", start, 60), ciJob("test", "failure", start, 100))
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	if err := h.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	// The rerun: the run is now at attempt 2; the listing gives lint as a copy with the same
	// start, test again with a new start.
	src.mu.Lock()
	src.runs[repo][0].Attempt = 2
	lint := ciJob("lint", "success", start, 60)
	lint.ID, lint.Attempt = 9001, 2
	test := ciJob("test", "success", start.Add(20*time.Minute), 110)
	test.ID, test.Attempt = 9002, 2
	src.jobs[5] = append(src.jobs[5], lint, test)
	src.mu.Unlock()
	if err := h.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	var tests, lints, passedAfterFail int
	_ = db.Owner.QueryRow("SELECT count(*) FROM book.ci_jobs WHERE job = 'test'").Scan(&tests)
	_ = db.Owner.QueryRow("SELECT count(*) FROM book.ci_jobs WHERE job = 'lint'").Scan(&lints)
	_ = db.Owner.QueryRow("SELECT count(*) FROM book.ci_jobs WHERE job = 'test' AND run_attempt = 2 AND conclusion = 'success'").Scan(&passedAfterFail)
	if tests != 2 || lints != 1 || passedAfterFail != 1 {
		t.Fatalf("test rows %d, lint rows %d, attempt 2 passes %d; want 2, 1, 1", tests, lints, passedAfterFail)
	}
}

func TestCIHistoryUnreadableRepositoryIsMarkedAndOthersContinue(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	tenant.Repos = []string{"github.com/example-owner/locked", "github.com/example-owner/open"}
	src := &ciSource{fail: map[string]error{"example-owner/locked": errors.New("github: 403 Resource not accessible by integration")}}
	src.add("example-owner/open", 1, ciNow.Add(-time.Hour), ciJob("test", "success", ciNow.Add(-time.Hour), 60))
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	if err := h.Collect(t.Context(), tenant); err == nil {
		t.Fatal("an unreadable repository gave no error")
	}
	rows, err := db.Owner.Query("SELECT repo, last_error <> '', last_ok_at IS NOT NULL FROM book.ci_sources ORDER BY repo")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	got := map[string][2]bool{}
	for rows.Next() {
		var repo string
		var bad, ok bool
		if err := rows.Scan(&repo, &bad, &ok); err != nil {
			t.Fatal(err)
		}
		got[repo] = [2]bool{bad, ok}
	}
	if got["example-owner/locked"] != [2]bool{true, false} || got["example-owner/open"] != [2]bool{false, true} {
		t.Fatalf("sources = %v; want the locked repository with an error and no success, the open one the reverse", got)
	}
	if n := countRows(t, db, "ci_runs"); n != 1 {
		t.Fatalf("ci_runs = %d, want the open repository's one run", n)
	}
	// Access comes back: the error clears.
	src.mu.Lock()
	src.fail = nil
	src.mu.Unlock()
	if err := h.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	var bad int
	_ = db.Owner.QueryRow("SELECT count(*) FROM book.ci_sources WHERE last_error <> ''").Scan(&bad)
	if bad != 0 {
		t.Fatalf("%d repositories still marked unread after a good read", bad)
	}
}

func TestCIHistoryDropsRowsOlderThan90Days(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	repo := "example-owner/example-solo"
	src := &ciSource{}
	old := ciNow.Add(-91 * 24 * time.Hour)
	src.add(repo, 1, old, ciJob("test", "success", old, 60))
	src.add(repo, 2, ciNow.Add(-time.Hour), ciJob("test", "success", ciNow.Add(-time.Hour), 60))
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	if err := h.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	if jobs, runs := countRows(t, db, "ci_jobs"), countRows(t, db, "ci_runs"); jobs != 1 || runs != 1 {
		t.Fatalf("jobs %d, runs %d; want only the recent run kept", jobs, runs)
	}
}

func TestCIHistoryRunReadsInTheBackgroundOnceAnHour(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	src := &ciSource{done: make(chan struct{}, 4)}
	now := ciNow
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return now }}
	for range 3 { // three ticks within the hour: one read
		if err := h.Run(t.Context(), tenant); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-src.done:
	case <-time.After(10 * time.Second):
		t.Fatal("no read started")
	}
	time.Sleep(200 * time.Millisecond)
	now = now.Add(61 * time.Minute)
	if err := h.Run(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	select {
	case <-src.done:
	case <-time.After(10 * time.Second):
		t.Fatal("no second read after an hour")
	}
	if n := len(src.done); n != 0 {
		t.Fatalf("%d extra reads", n)
	}
}

func TestCIHistoryOneBadRunDoesNotBlockNewerOnes(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	repo := "example-owner/example-solo"
	src := &ciSource{badRun: 1}
	for i := range 3 {
		at := ciNow.Add(-time.Duration(3-i) * time.Hour)
		src.add(repo, int64(i+1), at, ciJob("test", "success", at, 60))
	}
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	if err := h.Collect(t.Context(), tenant); err == nil {
		t.Fatal("the bad run raised no error")
	}
	if n := countRows(t, db, "ci_runs"); n != 2 {
		t.Fatalf("ci_runs = %d, want the 2 good runs stored past the bad one", n)
	}
}

func TestCIHistoryDormantRepositoryIsNotReadAgainEveryHour(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	repo := "example-owner/example-solo"
	src := &ciSource{}
	old := ciNow.Add(-200 * 24 * time.Hour)
	src.add(repo, 1, old, ciJob("test", "success", old, 60))
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	for range 2 {
		if err := h.Collect(t.Context(), tenant); err != nil {
			t.Fatal(err)
		}
	}
	if n := src.calls(); n != 0 {
		t.Fatalf("%d job calls for runs older than the retention, want 0", n)
	}
}

func TestCIHistoryRecordsASignalOnceAndNeverOpensATask(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	tenant := soloTenant()
	repo := "example-owner/example-solo"
	src := &ciSource{}
	// 45 runs: the test job takes 100 s, and 200 s in the last 10.
	for i := range 45 {
		at := ciNow.Add(-time.Duration(45-i) * time.Hour)
		secs := 100
		if i >= 35 {
			secs = 200
		}
		src.add(repo, int64(i+1), at, ciJob("test", "success", at, secs))
	}
	h := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return ciNow }}
	for range 2 {
		if err := h.Collect(t.Context(), tenant); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string) int {
		var n int
		if err := db.Owner.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("SELECT count(*) FROM book.events WHERE kind = 'ci.signal'"); n != 2 {
		t.Fatalf("%d signal events after two reads, want 2 (the job and the pull request wait, once each)", n)
	}
	if n := count("SELECT count(*) FROM book.tasks"); n != 0 {
		t.Fatalf("%d tasks opened by a shadow signal, want 0", n)
	}
	// After the 14 days the same standing signal is recorded again. The book stamps its events with
	// the real clock, so "later" counts from the real clock too: counting from ciNow broke this test
	// once the real time passed ciNow + 1 day + 14 days - 15 days (2026-12-03 12:00 UTC).
	later := &periodic.CIHistory{Pool: pool, Source: src, Now: func() time.Time { return time.Now().Add(15 * 24 * time.Hour) }}
	if err := later.Collect(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	if n := count("SELECT count(*) FROM book.events WHERE kind = 'ci.signal'"); n != 4 {
		t.Fatalf("%d signal events after 15 days, want 4", n)
	}
}
