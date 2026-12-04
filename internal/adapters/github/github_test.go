package github_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/github"
	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/control/codehost"
)

const (
	token = "ghs-test-token-never-in-errors" //nolint:gosec // G101: a fixed fake token for tests
	repo  = "example/app"
)

func setup(t *testing.T) (*github.Client, *fake.Server) {
	t.Helper()
	srv := fake.New(t, token)
	return &github.Client{BaseURL: srv.URL, Token: token}, srv
}

func TestHandOverFlow(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	ctx := t.Context()
	ref, err := c.OpenPR(ctx, codehost.OpenPR{Repo: repo, Head: "ns/1", Base: "main", Title: "feat: csv export", Body: "what and why", Draft: true})
	if err != nil || ref.Number != 1 || len(ref.HeadSHA) != 40 {
		t.Fatalf("open: %+v, %v", ref, err)
	}
	if st, err := c.PRState(ctx, ref); err != nil || st.State != "open" || !st.Draft {
		t.Fatalf("state: %+v, %v", st, err)
	}
	if err := c.MarkReady(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if err := c.MarkReady(ctx, ref); err != nil { // already ready: nothing to do
		t.Fatal(err)
	}
	if err := c.RequestReviewers(ctx, ref, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	if err := c.AddLabels(ctx, ref, []string{"needs-human-review"}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetStatus(ctx, repo, ref.HeadSHA, codehost.CommitStatus{Context: "nightshift/human-review", State: "pending", Description: "waiting for the owner"}); err != nil {
		t.Fatal(err)
	}
	got, _ := srv.PR(repo, 1)
	if got.Draft || !slices.Equal(got.Reviewers, []string{"alice"}) || !slices.Equal(got.Labels, []string{"needs-human-review"}) {
		t.Fatalf("pull request: %+v", got)
	}
	if srv.Status(repo, ref.HeadSHA, "nightshift/human-review") != "pending" {
		t.Error("the status was not published")
	}

	srv.AddReview(repo, 1, fake.Review{
		User: "alice", State: "changes_requested", CommitSHA: ref.HeadSHA, Body: "Please add a test.",
		Comments: []fake.LineComment{{Path: "a.go", Body: "This panics on nil."}},
	})
	if rv, err := c.Reviews(ctx, ref); err != nil || len(rv) != 1 || rv[0].State != "changes_requested" || rv[0].User != "alice" || rv[0].Body != "Please add a test." {
		t.Fatalf("reviews: %+v, %v", rv, err)
	}
	srv.MergeAs(repo, 1, "alice")
	if st, err := c.PRState(ctx, ref); err != nil || st.State != "merged" || !st.Merged || st.MergedBy != "alice" {
		t.Fatalf("after the team merged: %+v, %v", st, err)
	}
}

// reviewsOfLongText make an answer far over the size of an ordinary one.
const reviewsOfLongText = 40

func TestReviewsAndLineCommentsArePaged(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	ctx := t.Context()
	ref := codehost.PRRef{Repo: repo, Number: 1}
	comments := []fake.LineComment{{Path: "a.go", DiffHunk: "@@ -1 +1,2 @@\n x\n+y := *p", Body: "This panics on nil."}}
	for range 120 {
		comments = append(comments, fake.LineComment{Path: "b.go", Body: "And here."})
	}
	srv.AddReview(repo, 1, fake.Review{User: "alice", State: "changes_requested", Comments: comments})
	lines, err := c.LineComments(ctx, ref, 1)
	if err != nil || !strings.HasPrefix(lines, "\na.go at `+y := *p`: This panics on nil.") || strings.Count(lines, "b.go") != 120 {
		t.Fatalf("line comments: %q, %v", lines, err)
	}
	long := strings.Repeat("界", 65536) // a page of the longest texts must still be read
	for i := range 120 {               // a second page: the newest review must still be seen
		body := ""
		if i < reviewsOfLongText {
			body = long
		}
		srv.AddReview(repo, 1, fake.Review{User: "stranger", State: "commented", Body: body})
	}
	srv.AddReview(repo, 1, fake.Review{User: "alice", State: "approved"})
	if rv, err := c.Reviews(ctx, ref); err != nil || len(rv) != 122 || rv[121].State != "approved" {
		t.Fatalf("paged reviews: %d, %v", len(rv), err)
	}
}

func TestCISummary(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	ctx := t.Context()
	head := strings.Repeat("a", 40)
	ci := func() codehost.CIResult {
		t.Helper()
		r, err := c.CI(ctx, repo, head)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := ci(); r.State != codehost.CIPending {
		t.Errorf("nothing reported yet: %+v", r)
	}
	srv.SetChecks(repo, head, fake.Check{Name: "lint", Status: "completed", Conclusion: "success"}, fake.Check{Name: "test", Status: "in_progress"})
	if r := ci(); r.State != codehost.CIPending {
		t.Errorf("a check still runs: %+v", r)
	}
	srv.SetChecks(repo, head, fake.Check{Name: "lint", Status: "completed", Conclusion: "success"}, fake.Check{Name: "test", Status: "completed", Conclusion: "failure"})
	if r := ci(); r.State != codehost.CIFailure || !slices.Equal(r.Failing, []string{"test"}) {
		t.Errorf("a check failed: %+v", r)
	}
	srv.SetChecks(repo, head, fake.Check{Name: "lint", Status: "completed", Conclusion: "success"})
	srv.SetStatus(repo, head, "nightshift/human-review", "pending") // the factory does not wait for itself
	if r := ci(); r.State != codehost.CISuccess {
		t.Errorf("all green: %+v", r)
	}
	srv.SetStatus(repo, head, "external/sonar", "failure")
	if r := ci(); r.State != codehost.CIFailure || !slices.Equal(r.Failing, []string{"external/sonar"}) {
		t.Errorf("an external status failed: %+v", r)
	}
}

// A fine-grained token gets 403 on check runs, as on the first live run.
func TestCIFromWorkflowRunsWhenChecksAreForbidden(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	srv.ForbidChecks()
	head := strings.Repeat("b", 40)
	want := func(state codehost.CIState, failing ...string) {
		t.Helper()
		r, err := c.CI(t.Context(), repo, head)
		if err != nil || r.State != state || !slices.Equal(r.Failing, failing) {
			t.Errorf("want %v %v, got %+v, %v", state, failing, r, err)
		}
	}
	want(codehost.CIPending)
	srv.SetChecks(repo, head, fake.Check{Name: "ci", Status: "in_progress"})
	want(codehost.CIPending)
	// The newer run of a workflow comes first and supersedes the failed one.
	srv.SetChecks(repo, head, fake.Check{Name: "ci", Status: "completed", Conclusion: "success"}, fake.Check{Name: "ci", Status: "completed", Conclusion: "failure"})
	want(codehost.CISuccess)
	srv.SetChecks(repo, head, fake.Check{Name: "ci", Status: "completed", Conclusion: "failure"})
	want(codehost.CIFailure, "ci")
}

// Anyone can open a pull request from a fork at the same commit, so that run reports on it too.
func TestCIIgnoresRunsFromForks(t *testing.T) {
	t.Parallel()
	green := fake.Check{Name: "ci", Status: "completed", Conclusion: "success"}
	red := fake.Check{Name: "ci", Status: "completed", Conclusion: "failure"}
	fork := func(c fake.Check) fake.Check { c.Fork = true; return c }
	waiting := fake.Check{Name: "ci", Status: "completed", Conclusion: "action_required", Fork: true}
	// More runs than one page holds, all newer than the repository's own.
	flood := func(own fake.Check) []fake.Check {
		return append(slices.Repeat([]fake.Check{fork(green)}, 150), own)
	}
	tests := map[string]struct {
		checks []fake.Check // newest first
		state  codehost.CIState
	}{
		"a fork waiting for approval does not fail ours": {[]fake.Check{waiting, green}, codehost.CISuccess},
		"a green fork does not hide our failure":         {[]fake.Check{fork(green), red}, codehost.CIFailure},
		"a running fork does not hold ours":              {[]fake.Check{{Name: "ci", Status: "queued", Fork: true}, green}, codehost.CISuccess},
		"only a fork has reported":                       {[]fake.Check{fork(green)}, codehost.CIPending},
		"a deleted fork is still a fork":                 {[]fake.Check{{Name: "ci", Status: "completed", Conclusion: "success", Fork: true, Deleted: true}}, codehost.CIPending},
		"a flood of forks hides no failure":              {flood(red), codehost.CIFailure},
		"a flood of forks blocks no success":             {flood(green), codehost.CISuccess},
	}
	for name, tc := range tests {
		for _, token403 := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, checks forbidden %v", name, token403), func(t *testing.T) {
				t.Parallel()
				c, srv := setup(t)
				if token403 {
					srv.ForbidChecks()
				}
				head := strings.Repeat("c", 40)
				srv.SetChecks(repo, head, tc.checks...)
				if r, err := c.CI(t.Context(), repo, head); err != nil || r.State != tc.state {
					t.Errorf("want %v, got %+v, %v", tc.state, r, err)
				}
			})
		}
	}
}

// A flood of fork runs can use up the rate limit between the two lists.
func TestCIGivesNoVerdictWhenTheOriginOfACheckIsUnknown(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	srv.ForbidActions()
	head := strings.Repeat("e", 40)
	srv.SetChecks(repo, head, fake.Check{Name: "ci", Status: "completed", Conclusion: "success", Fork: true})
	if r, err := c.CI(t.Context(), repo, head); err == nil {
		t.Fatalf("judged %+v without knowing where the check ran", r)
	}
}

// A rate limit on the check runs is also a 403. Falling back to the workflow runs would hide
// the checks of other apps, so there is no verdict.
func TestCIGivesNoVerdictWhenTheCheckRunsAreRateLimited(t *testing.T) {
	t.Parallel()
	tests := map[string]fake.Refusal{
		"secondary limit": {Message: "You have exceeded a secondary Rate Limit."},
		"retry after":     {Message: "slow down", Header: map[string]string{"Retry-After": "60"}},
		"nothing remains": {Message: "refused", Header: map[string]string{"X-RateLimit-Remaining": "0"}},
	}
	for name, refusal := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, srv := setup(t)
			head := strings.Repeat("9", 40)
			srv.SetChecks(repo, head, fake.Check{Name: "ci", Status: "completed", Conclusion: "success"})
			srv.LimitChecks(refusal)
			if r, err := c.CI(t.Context(), repo, head); err == nil {
				t.Fatalf("judged %+v from the workflow runs alone", r)
			}
		})
	}
}

func TestCIDoesNotCountTheFactorysOwnStatusAsAReport(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	head := strings.Repeat("f", 40)
	srv.SetChecks(repo, head, fake.Check{Name: "ci", Status: "completed", Conclusion: "success", Fork: true})
	srv.SetStatus(repo, head, "nightshift/human-review", "success")
	if r, err := c.CI(t.Context(), repo, head); err != nil || r.State != codehost.CIPending {
		t.Fatalf("want pending, got %+v, %v", r, err)
	}
}

func TestCIRefusesToJudgeATruncatedList(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	head := strings.Repeat("d", 40)
	srv.SetChecks(repo, head, slices.Repeat([]fake.Check{{Name: "ci", Status: "completed", Conclusion: "success"}}, 1001)...)
	if r, err := c.CI(t.Context(), repo, head); err == nil {
		t.Fatalf("judged %+v from a part of the runs", r)
	}
}

func TestErrorsNeverCarryTheToken(t *testing.T) {
	t.Parallel()
	srv := fake.New(t, token)
	bad := &github.Client{BaseURL: srv.URL, Token: "wrong-secret-token"}
	_, err := bad.OpenPR(t.Context(), codehost.OpenPR{Repo: repo, Head: "ns/1", Base: "main"})
	var ge *github.Error
	if !errors.As(err, &ge) || ge.Status != 401 || strings.Contains(err.Error(), "wrong-secret-token") {
		t.Fatalf("error: %v", err)
	}
}

func TestBadInputIsRefusedBeforeTheNetwork(t *testing.T) {
	t.Parallel()
	c := &github.Client{BaseURL: "http://127.0.0.1:1", Token: token} // nothing listens: any request would fail differently
	ctx := t.Context()
	for name, err := range map[string]error{
		"repo with a path":   func() error { _, err := c.OpenPR(ctx, codehost.OpenPR{Repo: "a/b/../../c"}); return err }(),
		"repo without owner": func() error { _, err := c.CI(ctx, "app", strings.Repeat("a", 40)); return err }(),
		"short sha":          func() error { _, err := c.CI(ctx, repo, "abc"); return err }(),
		"status state":       c.SetStatus(ctx, repo, strings.Repeat("a", 40), codehost.CommitStatus{Context: "x", State: "great"}),
	} {
		if err == nil || !strings.Contains(err.Error(), "bad") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMergeRefusesAMovedHead(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	ctx := t.Context()
	ref, err := c.OpenPR(ctx, codehost.OpenPR{Repo: repo, Head: "ns/2", Base: "main", Title: "feat: x"})
	if err != nil {
		t.Fatal(err)
	}
	stale := ref
	srv.PushHead(repo, ref.Number, "new")
	if _, err := c.Merge(ctx, stale); err == nil {
		t.Fatal("merged a head that moved")
	}
	ref.HeadSHA = srv.PushHead(repo, ref.Number, "newer")
	if sha, err := c.Merge(ctx, ref); err != nil || len(sha) != 40 {
		t.Fatalf("merge: %q %v", sha, err)
	}
	if st, _ := c.PRState(ctx, ref); !st.Merged {
		t.Fatalf("state: %+v", st)
	}
}

// A failing check run says why: its summary and the messages it put on lines come with the
// verdict, so Builder is not blind to what failed.
func TestCIDetailOfAFailingCheck(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	head := strings.Repeat("c", 40)
	srv.SetChecks(repo, head,
		fake.Check{Name: "lint", Status: "completed", Conclusion: "success", Summary: "all fine"},
		fake.Check{Name: "test", Status: "completed", Conclusion: "failure", Summary: "1 test failed", Annotations: []string{"TestExport: want header row"}},
	)
	r, err := c.CI(t.Context(), repo, head)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"test:", "1 test failed", "TestExport: want header row"} {
		if !strings.Contains(r.Detail, want) {
			t.Errorf("detail lacks %q: %q", want, r.Detail)
		}
	}
	if strings.Contains(r.Detail, "all fine") {
		t.Errorf("a passing check is in the detail: %q", r.Detail)
	}
}

// Regression (onboarding of a new tenant, 2026-11-29): a run the code host refused to start for
// the account is told apart from a failure, and a run held in a queue counts as reported.
func TestCINamesChecksThatNeverStarted(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	head := strings.Repeat("d", 40)
	refusal := "The job was not started because recent account payments have failed or your spending limit needs to be increased."
	srv.SetChecks(repo, head, fake.Check{Name: "verify", Status: "completed", Conclusion: "failure", HostNote: refusal})
	if r, err := c.CI(t.Context(), repo, head); err != nil || r.State != codehost.CIFailure || !r.NotStarted {
		t.Fatalf("refused run: %+v, %v", r, err)
	}
	// Review of #542: a refusal fails every job, more than the runs whose detail is read.
	var many []fake.Check
	for i := range 7 { // more than the 5 runs whose detail is read
		many = append(many, fake.Check{Name: fmt.Sprintf("job-%d", i), Status: "completed", Conclusion: "failure", HostNote: refusal})
	}
	srv.SetChecks(repo, head, many...)
	if r, err := c.CI(t.Context(), repo, head); err != nil || !r.NotStarted {
		t.Fatalf("many refused runs: %+v, %v", r, err)
	}
	// A real failure beside it is Builder's; a test that prints the words on a line is too.
	srv.SetChecks(repo, head,
		fake.Check{Name: "verify", Status: "completed", Conclusion: "failure", HostNote: refusal},
		fake.Check{Name: "test", Status: "completed", Conclusion: "failure", Annotations: []string{refusal}})
	if r, err := c.CI(t.Context(), repo, head); err != nil || r.NotStarted {
		t.Fatalf("a real failure is not a refusal: %+v, %v", r, err)
	}
	srv.SetChecks(repo, head, fake.Check{Name: "verify", Status: "queued", Waiting: true})
	if r, err := c.CI(t.Context(), repo, head); err != nil || r.State != codehost.CIPending || r.Reported != 1 {
		t.Fatalf("waiting run: %+v, %v", r, err)
	}
}

// A call that died after GitHub opened the pull request but before the factory recorded its
// number is repeated by the next tick (plan R2, ADR 0018): it must get the same pull request.
func TestOpenPRTwiceReturnsTheSamePullRequest(t *testing.T) {
	t.Parallel()
	c, _ := setup(t)
	ctx := t.Context()
	in := codehost.OpenPR{Repo: repo, Head: "ns/7", Base: "main", Title: "feat: x", Draft: true}
	first, err := c.OpenPR(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	again, err := c.OpenPR(ctx, in)
	if err != nil || again != first {
		t.Fatalf("second open = %+v, %v; want %+v", again, err, first)
	}
	other, err := c.OpenPR(ctx, codehost.OpenPR{Repo: repo, Head: "ns/8", Base: "main", Title: "feat: y"})
	if err != nil || other.Number == first.Number {
		t.Fatalf("another branch must get its own pull request: %+v, %v", other, err)
	}
}

// A refusal that is not a duplicate stays an error.
func TestOpenPRRefusalIsNotHiddenByTheLookup(t *testing.T) {
	t.Parallel()
	c, _ := setup(t)
	if _, err := c.OpenPR(t.Context(), codehost.OpenPR{Repo: repo, Head: "", Base: "main"}); err == nil {
		t.Fatal("an invalid request opened a pull request")
	}
}

// The conductor repeats a step after a crash (plan R2): a second call of each hand-over call
// on the same pull request must succeed and change nothing more.
func TestHandOverCallsRepeatWithoutError(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	ctx := t.Context()
	ref, err := c.OpenPR(ctx, codehost.OpenPR{Repo: repo, Head: "ns/9", Base: "main", Title: "feat: z", Draft: true})
	if err != nil {
		t.Fatal(err)
	}
	st := codehost.CommitStatus{Context: "nightshift/human-review", State: "pending", Description: "waiting"}
	for i := range 2 {
		if err := c.AddLabels(ctx, ref, []string{"nightshift/human-review"}); err != nil {
			t.Fatalf("labels, call %d: %v", i+1, err)
		}
		if err := c.RequestReviewers(ctx, ref, []string{"alice"}); err != nil {
			t.Fatalf("reviewers, call %d: %v", i+1, err)
		}
		if err := c.SetStatus(ctx, repo, ref.HeadSHA, st); err != nil {
			t.Fatalf("status, call %d: %v", i+1, err)
		}
		if err := c.MarkReady(ctx, ref); err != nil {
			t.Fatalf("ready, call %d: %v", i+1, err)
		}
	}
	got, _ := srv.PR(repo, ref.Number)
	if got.Draft || !slices.Equal(got.Labels, []string{"nightshift/human-review"}) || !slices.Equal(got.Reviewers, []string{"alice"}) {
		t.Errorf("after two rounds: %+v; want ready, one label, one reviewer", got)
	}
	if got := srv.Status(repo, ref.HeadSHA, "nightshift/human-review"); got != "pending" {
		t.Errorf("status = %q, want pending", got)
	}
}

// Regression (live round 2026-11-29): the digest showed GitHub's raw 403 answer for code scanning.
// Reason says it in plain words, without the answer's body.
func TestErrorReasonIsPlain(t *testing.T) {
	t.Parallel()
	body := `{"message":"Resource not accessible by integration","documentation_url":"https://docs.github.com"}`
	for _, tc := range []struct {
		err  github.Error
		want string
	}{
		{github.Error{Status: 403, Path: "/repos/example/app/code-scanning/alerts?state=open", Body: body}, "the token has no code-scanning access"},
		{github.Error{Status: 403, Path: "/repos/example/app/pulls", Body: body}, "the token has no access"},
		{github.Error{Status: 403, Path: "/repos/example/app/code-scanning/alerts", Body: `{"message":"Code scanning is not enabled for this repository."}`}, "code scanning is not enabled on this repository"},
		{github.Error{Status: 403, Path: "/repos/example/app/code-scanning/alerts", Body: `{"message":"Advanced Security must be enabled for this repository to use code scanning."}`}, "code scanning is not enabled on this repository"},
		{github.Error{Status: 403, Path: "/repos/example/app/code-scanning/alerts", Body: `{"message":"Forbidden"}`}, "code scanning is off, or the token cannot read it"},
		{github.Error{Status: 403, Path: "/repos/example/app/pulls", Body: "API rate limit exceeded", RateLimited: true}, "GitHub rate limit hit, try later"},
		{github.Error{Status: 404, Path: "/repos/example/app/code-scanning/alerts"}, "not found, or the token has no code-scanning access"},
		{github.Error{Status: 401}, "GitHub refused the token"},
		{github.Error{Status: 502, Body: "<html>"}, "GitHub answered status 502"},
	} {
		if got := tc.err.Reason(); got != tc.want {
			t.Errorf("%d %s: %q, want %q", tc.err.Status, tc.err.Path, got, tc.want)
		}
	}
}

// Regression (a real tenant's task, 2026-12-03): an Actions job whose annotations said only
// "Process completed with exit code 2" reached Builder without the failing tests, and a person
// had to paste them from the log. The failure lines of the job's log now come with the verdict.
func TestCIDetailCarriesTheFailingJobLog(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	head := strings.Repeat("e", 40)
	log := strings.Join([]string{
		"2026-12-03T16:10:00.0000000Z ##[group]Run make test-integration",
		"2026-12-03T16:10:00.1000000Z make test-integration",
		"2026-12-03T16:10:01.0000000Z ============================= test session starts ==============================",
		"2026-12-03T16:10:02.0000000Z tests/test_prices.py::test_daily_close PASSED",
		"2026-12-03T16:10:03.0000000Z tests/test_prices.py::test_weekly_rollup FAILED",
		"2026-12-03T16:10:03.5000000Z E       AssertionError: assert 7 == 5",
		"2026-12-03T16:10:03.6000000Z tests/test_prices.py:42: AssertionError",
		"2026-12-03T16:10:04.0000000Z FAILED tests/test_prices.py::test_weekly_rollup - AssertionError: assert 7 == 5",
		"2026-12-03T16:10:04.1000000Z \x1b[31m1 failed, 1 passed in 2.10s\x1b[0m",
		"2026-12-03T16:10:04.2000000Z make: *** [Makefile:12: test-integration] Error 1",
		"2026-12-03T16:10:04.3000000Z ##[error]Process completed with exit code 2.",
		"2026-12-03T16:10:05.0000000Z Post job cleanup.",
	}, "\n")
	srv.SetChecks(repo, head,
		fake.Check{Name: "lint", Status: "completed", Conclusion: "success", Log: "all fine"},
		fake.Check{Name: "test-integration", Status: "completed", Conclusion: "failure", Annotations: []string{"Process completed with exit code 2."}, Log: log},
	)
	r, err := c.CI(t.Context(), repo, head)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"from the job log:", "FAILED tests/test_prices.py::test_weekly_rollup", "AssertionError: assert 7 == 5", "1 failed, 1 passed", "make: *** [Makefile:12: test-integration] Error 1"} {
		if !strings.Contains(r.Detail, want) {
			t.Errorf("detail lacks %q: %q", want, r.Detail)
		}
	}
	for _, not := range []string{"2026-12-03T16:10", "\x1b[", "##[group]", "all fine"} {
		if strings.Contains(r.Detail, not) {
			t.Errorf("detail has %q: %q", not, r.Detail)
		}
	}
	// A finished job's log does not change: the next poll does not download it again.
	if _, err := c.CI(t.Context(), repo, head); err != nil || srv.LogCalls() != 1 {
		t.Fatalf("log read %d times, %v", srv.LogCalls(), err)
	}
}

// A log the code host cannot give leaves the rest of the detail as it was.
func TestCIDetailWithoutTheJobLog(t *testing.T) {
	t.Parallel()
	srv := fake.New(t, token)
	c := &github.Client{BaseURL: srv.URL, Token: token}
	head := strings.Repeat("f", 40)
	srv.SetChecks(repo, head, fake.Check{Name: "test", Status: "completed", Conclusion: "failure", Summary: "1 test failed"})
	r, err := c.CI(t.Context(), repo, head)
	if err != nil || r.State != codehost.CIFailure || !strings.Contains(r.Detail, "1 test failed") || strings.Contains(r.Detail, "job log") {
		t.Fatalf("%+v, %v", r, err)
	}
}

// Review of #619: a log the code host cannot give is not asked for again on every poll, and many
// line messages do not push the log out of the bound.
func TestCIJobLogFailureIsCachedAndTheLogSurvivesManyAnnotations(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	head := strings.Repeat("9", 40)
	srv.SetChecks(repo, head, fake.Check{Name: "test", Status: "completed", Conclusion: "failure", LogGone: true})
	for range 3 {
		if r, err := c.CI(t.Context(), repo, head); err != nil || r.State != codehost.CIFailure {
			t.Fatalf("%+v, %v", r, err)
		}
	}
	if n := srv.LogCalls(); n != 1 {
		t.Fatalf("a gone log was asked for %d times", n)
	}
	var notes []string
	for i := range 20 {
		notes = append(notes, fmt.Sprintf("lint %d: %s", i, strings.Repeat("w", 600)))
	}
	head = strings.Repeat("8", 40)
	srv.SetChecks(repo, head, fake.Check{Name: "lint", Status: "completed", Conclusion: "failure", Annotations: notes, Log: "--- FAIL: TestKept\n##[error]exit 1\n"})
	if r, err := c.CI(t.Context(), repo, head); err != nil || !strings.Contains(r.Detail, "--- FAIL: TestKept") {
		t.Fatalf("the log was pushed out: %+v, %v", r, err)
	}
}

// ClosePR leaves the comment first, then closes; a merged pull request is refused, as on GitHub.
func TestClosePRCommentsAndCloses(t *testing.T) {
	t.Parallel()
	c, srv := setup(t)
	ctx := t.Context()
	ref, err := c.OpenPR(ctx, codehost.OpenPR{Repo: repo, Head: "ns/1", Base: "main", Title: "feat: x", Draft: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ClosePR(ctx, ref, "Task #1 was canceled."); err != nil {
		t.Fatal(err)
	}
	got, _ := srv.PR(repo, 1)
	if got.State != "closed" || got.Merged || !slices.Equal(got.Comments, []string{"Task #1 was canceled."}) {
		t.Fatalf("pull request: %+v", got)
	}
	if st, err := c.PRState(ctx, ref); err != nil || st.State != "closed" {
		t.Fatalf("state: %+v, %v", st, err)
	}
	other, err := c.OpenPR(ctx, codehost.OpenPR{Repo: repo, Head: "ns/2", Base: "main", Title: "feat: y"})
	if err != nil {
		t.Fatal(err)
	}
	srv.Merge(repo, other.Number)
	if err := c.ClosePR(ctx, other, "x"); err == nil {
		t.Fatal("closing a merged pull request succeeded")
	}
	if got, _ := srv.PR(repo, other.Number); len(got.Comments) != 0 {
		t.Fatalf("a refused close left a comment: %q", got.Comments)
	}
}
