package summary

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

func repeat(v float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func join3(parts ...[]float64) []float64 { return slices.Concat(parts...) }

func drift(from, perRun float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = from * math.Pow(1+perRun, float64(i))
	}
	return out
}

func TestJudgeSlow(t *testing.T) {
	t.Parallel()
	spike := repeat(100, 40)
	spike[35] = 900
	fourSlow := join3(repeat(100, 36), repeat(300, 4))
	fourSlowOfTen := join3(repeat(100, 36), []float64{100, 100, 100, 100, 100, 100, 300, 300, 300, 300})
	alternating := make([]float64, 45)
	for i := range alternating {
		alternating[i] = 60 + 60*float64(i%2)
	}
	cases := []struct {
		name string
		xs   []float64
		want CIState
	}{
		{"29 samples are still learning", repeat(100, 29), CILearning},
		{"steady", repeat(100, 45), CIOK},
		{"a step up that held for 10 runs", join3(repeat(100, 35), repeat(200, 10)), CISlow},
		{"a step up seen for 5 runs is not confirmed yet", join3(repeat(100, 40), repeat(200, 5)), CIOK},
		{"one spike", spike, CIOK},
		{"4 slow runs of 10", fourSlowOfTen, CIOK},
		{"4 slow runs at the end", fourSlow, CIOK},
		{"10 slow runs then back to normal", join3(repeat(100, 35), repeat(200, 10), repeat(100, 10)), CIOK},
		{"a small step is not slow: +20%", join3(repeat(100, 35), repeat(120, 10)), CIOK},
		{"a step of 30% but under 30 seconds", join3(repeat(50, 35), repeat(70, 10)), CIOK},
		{"a slow drift under the ceiling moves the baseline with it", drift(100, 0.01, 60), CIOK},
		{"a job with two speeds", alternating, CIOK},
		{"39 samples are too few for a baseline of 30", join3(repeat(100, 29), repeat(200, 10)), CIOK},
		{"44 samples: the confirmation has no full baseline yet", join3(repeat(100, 34), repeat(200, 10)), CIOK},
		{"45 samples are the fewest that can confirm", join3(repeat(100, 35), repeat(200, 10)), CISlow},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := JudgeSlow(c.xs); got != c.want {
				t.Errorf("JudgeSlow(%d samples) = %s, want %s", len(c.xs), got, c.want)
			}
		})
	}
}

func TestJudgeCeiling(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		xs   []float64
		want CIState
	}{
		{"learning", repeat(900, 20), CILearning},
		{"under", repeat(500, 40), CIOK},
		{"a slow drift over the ceiling that the baseline absorbs", drift(500, 0.01, 60), CIOverCeiling},
		{"the same drift is not slow against its own baseline", nil, CIOK},
		{"4 long waits of 10", join3(repeat(500, 36), repeat(900, 4)), CIOK},
	}
	for _, c := range cases {
		if c.xs == nil {
			if JudgeSlow(drift(500, 0.01, 60)) != CIOK {
				t.Errorf("%s: JudgeSlow flagged it", c.name)
			}
			continue
		}
		if got := JudgeCeiling(c.xs); got != c.want {
			t.Errorf("%s: JudgeCeiling = %s, want %s", c.name, got, c.want)
		}
	}
}

// gitCancel is how the code host spells a canceled conclusion.
const gitCancel = "cancel" + "led"

func TestFlakyRuns(t *testing.T) {
	t.Parallel()
	pad := func(runs [][]string) [][]string { // a job with 30 runs: the ones given, then passes
		for len(runs) < 30 {
			runs = append(runs, []string{"success"})
		}
		return runs
	}
	ff := []string{"failure", "success"} // failed, rerun, passed on the same commit
	cases := []struct {
		name string
		runs [][]string
		want CIState
	}{
		{"three reruns that pass", [][]string{ff, ff, ff}, CIFlaky},
		{"two reruns that pass", [][]string{ff, ff, {"success"}}, CIOK},
		{"failures a new commit fixed are other runs", [][]string{{"failure"}, {"success"}, {"failure"}, {"success"}, {"failure"}, {"success"}}, CIOK},
		{"a pass then a failure is not flaky", [][]string{{"success", "failure"}, {"success", "failure"}, {"success", "failure"}}, CIOK},
		{"a timeout then a pass counts", [][]string{{"timed_out", "success"}, ff, ff}, CIFlaky},
		{"a cancel then a pass does not", [][]string{{gitCancel, "success"}, {gitCancel, "success"}, {gitCancel, "success"}}, CIOK},
	}
	if got := JudgeFlaky([][]string{ff, ff, ff}); got != CILearning {
		t.Errorf("a job with 3 runs is learning, got %s", got)
	}
	for _, c := range cases {
		if got := JudgeFlaky(pad(c.runs)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestPercentilesAndMedian(t *testing.T) {
	t.Parallel()
	xs := []float64{5, 1, 3, 2, 4, 10, 9, 8, 7, 6}
	if m := median(xs); m != 5.5 {
		t.Errorf("median = %v, want 5.5", m)
	}
	if p := p90(xs); p != 9 {
		t.Errorf("p90 = %v, want 9", p)
	}
	if median(nil) != 0 || p90(nil) != 0 {
		t.Error("empty series must give 0")
	}
}

func TestCILines(t *testing.T) {
	t.Parallel()
	h := CIHealth{
		Repos: []CIRepo{
			{Repo: "example/young", Runs: 12},
			{Repo: "example/locked", Unknown: "403"},
			{Repo: "example/app", Runs: 80, Wait: &CIWait{Median: 252, P90: 366, Before: 225}, Slowest: &CIJob{Job: "test", Median: 126}, Flaky: []string{"verify / e2e"}},
			{Repo: "example/quiet", Runs: 80},
		},
		New: []CISignal{{State: CISlow, Repo: "example/app", Workflow: "verify", Job: "te`st", Recent: 200, Before: 120}},
	}
	got := strings.Join(h.Lines(true), "\n")
	for _, want := range []string{
		"CI `example/young`: learning, 12 of 30 runs.",
		"CI `example/locked`: unknown, the factory could not read its runs (403).",
		"CI `example/app`: pull request wait median 4.2 min, p90 6.1 min (+12% against before); slowest job `test` 2.1 min; flaky: verify / e2e.",
		"CI `example/quiet`: no pull request runs in the last 90 days.",
		"CI signal (shadow, no task opened): `example/app`, workflow `verify`, job `te'st` is slower: median 3.3 min over the last 10 runs, 2.0 min before.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lines miss %q in:\n%s", want, got)
		}
	}
	if only := h.Lines(false); len(only) != 1 || !strings.HasPrefix(only[0], "CI signal") {
		t.Errorf("outside the weekly line only the new signal shows: %q", only)
	}
	if (CIHealth{}).Lines(true) != nil {
		t.Error("a tenant without repositories says nothing")
	}
}

func insertJob(t *testing.T, q *bookdb.Queries, repo string, run int64, attempt int32, job, event, conclusion string, started time.Time, secs int) {
	t.Helper()
	ts := func(at time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: at, Valid: true} }
	created := started
	if attempt > 1 {
		created = started.Add(-30 * time.Minute) // a rerun starts 30 minutes after its run was created
	}
	if _, err := q.CIInsertJob(t.Context(), bookdb.CIInsertJobParams{
		Tenant: "example-solo", Repo: repo, RunID: run, RunAttempt: attempt, JobID: run*1000 + int64(attempt)*100 + int64(len(job))*10 + int64(job[0]%10), Workflow: "verify", Job: job, Event: event,
		OnDefault: false, HeadSha: "abc", Conclusion: conclusion, StartedAt: ts(started), CompletedAt: ts(started.Add(time.Duration(secs) * time.Second)), RunCreatedAt: ts(created),
	}); err != nil {
		t.Fatal(err)
	}
}

func seedCIBook(t *testing.T, q *bookdb.Queries, now time.Time) {
	t.Helper()
	const repo = "example/app"
	// 50 pull request runs, an hour apart: job `test` takes 100 s, then 200 s for the last 10;
	// job `lint` is steady; every run waits as long as its test job. In runs 31, 34 and 37 `e2e` failed
	// and passed on the rerun.
	for i := range 50 {
		at := now.Add(-time.Duration(50-i) * time.Hour)
		secs := 100
		if i >= 40 {
			secs = 200
		}
		run := int64(i + 1)
		insertJob(t, q, repo, run, 1, "test", "pull_request", "success", at, secs)
		insertJob(t, q, repo, run, 1, "lint", "pull_request", "success", at, 40)
		if i == 30 || i == 33 || i == 36 {
			insertJob(t, q, repo, run, 1, "e2e", "pull_request", "failure", at, 60)
			insertJob(t, q, repo, run, 2, "e2e", "pull_request", "success", at.Add(30*time.Minute), 60)
		} else {
			insertJob(t, q, repo, run, 1, "e2e", "pull_request", "success", at, 60)
		}
	}
	// A young repository, one that cannot be read, and a push to another branch.
	for i := range 5 {
		insertJob(t, q, "example/young", int64(900+i), 1, "test", "pull_request", "success", now.Add(-time.Duration(i+1)*time.Hour), 50)
		if err := q.CIMarkRunRead(t.Context(), bookdb.CIMarkRunReadParams{Tenant: "example-solo", Repo: "example/young", RunID: int64(900 + i), RunAttempt: 1, RunCreatedAt: pgtype.Timestamptz{Time: now.Add(-time.Duration(i+1) * time.Hour), Valid: true}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.CISourceFailed(t.Context(), bookdb.CISourceFailedParams{Tenant: "example-solo", Repo: "example/locked", LastError: "403 no actions right"}); err != nil {
		t.Fatal(err)
	}
	insertJob(t, q, repo, 777, 1, "test", "push", "success", now.Add(-time.Hour), 9999)
	for i := range 50 {
		if err := q.CIMarkRunRead(t.Context(), bookdb.CIMarkRunReadParams{Tenant: "example-solo", Repo: repo, RunID: int64(i + 1), RunAttempt: 1, RunCreatedAt: pgtype.Timestamptz{Time: now.Add(-time.Duration(50-i) * time.Hour), Valid: true}}); err != nil {
			t.Fatal(err)
		}
	}

}

func TestBuildCIFromTheBook(t *testing.T) {
	db := pgtest.Start(t)
	pool := db.ServicePool(t)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	seedCIBook(t, bookdb.New(pool), now)
	const repo = "example/app"
	h, err := BuildCI(t.Context(), pool, "example-solo", now.Add(-24*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]CIRepo{}
	for _, r := range h.Repos {
		by[r.Repo] = r
	}
	if u := by["example/locked"]; u.Unknown == "" {
		t.Errorf("an unreadable repository must be unknown: %+v", u)
	}
	if y := by["example/young"]; !y.Learning() || y.Runs != 5 {
		t.Errorf("young repository: %+v, want learning with 5 runs", y)
	}
	app := by[repo]
	if app.Slowest == nil || app.Slowest.Job != "test" || app.Slowest.Median != 200 {
		t.Errorf("slowest job = %+v, want test at 200 s (the push of another branch is not a pull request run)", app.Slowest)
	}
	if app.Wait == nil || app.Wait.Median != 200 || app.Wait.Before != 100 || app.Wait.State != CISlow {
		t.Errorf("wait = %+v, want median 200, before 100, slow", app.Wait)
	}
	if !slices.Equal(app.Flaky, []string{"verify / e2e"}) {
		t.Errorf("flaky = %v, want the e2e job", app.Flaky)
	}
	var kinds []string
	for _, s := range h.Signals {
		kinds = append(kinds, string(s.State)+":"+s.Job)
	}
	slices.Sort(kinds)
	if want := []string{"flaky:e2e", "slow:", "slow:test"}; !slices.Equal(kinds, want) {
		t.Errorf("signals = %v, want %v (the lint job did not change)", kinds, want)
	}
	if len(h.New) != 0 {
		t.Errorf("nothing was recorded yet, new = %v", h.New)
	}
}

func TestDigestShowsTheCINumbersOnMondayAndNewSignalsEveryDay(t *testing.T) {
	t.Parallel()
	ci := CIHealth{
		Repos: []CIRepo{{Repo: "example/app", Runs: 5}},
		New:   []CISignal{{State: CIFlaky, Repo: "example/app", Workflow: "verify", Job: "e2e", Flaky: 3}},
	}
	monday := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if monday.Weekday() != time.Monday {
		t.Fatal("test date is not a Monday")
	}
	on := Digest{Summary: Summary{Since: monday.Add(-24 * time.Hour), Until: monday, CI: ci}}.head()
	if !strings.Contains(on, "CI `example/app`: learning, 5 of 30 runs.") || !strings.Contains(on, "CI signal") {
		t.Errorf("Monday digest misses the numbers or the signal:\n%s", on)
	}
	off := Digest{Summary: Summary{Since: monday, Until: monday.Add(24 * time.Hour), CI: ci}}.head()
	if strings.Contains(off, "learning") || !strings.Contains(off, "CI signal") {
		t.Errorf("Tuesday digest must name the new signal and hold the weekly numbers:\n%s", off)
	}
	status := Summary{CI: ci}.Format()
	if !strings.Contains(status, "CI `example/app`: learning") {
		t.Errorf("the status always carries the numbers:\n%s", status)
	}
}
