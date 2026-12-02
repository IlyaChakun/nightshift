package outcome

import (
	"strings"
	"testing"
)

func TestBody(t *testing.T) {
	done := record{
		title: "Store the reports", state: "released", repo: "example/app", pr: 7, move: "release_done",
		request: "Keep the reports\nafter a restart", goal: "The reports survive a restart.",
		criteria: []string{"AC-1: it is listed"}, answers: []string{"no export"}, why: "a note from an earlier return",
		rules: []string{"go.vet"}, jobs: map[string]int{"lead": 2, "builder": 1}, cost: 1.234,
	}
	got := body(done)
	want := "Intent: The reports survive a restart.\nRequest: Keep the reports after a restart\nCriterion AC-1: it is listed\n" +
		"Owner: no export\nResult: released (release_done)\nPull request: example/app#7\nFindings: go.vet\nJobs: builder 1, lead 2; cost $1.23"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}

	stopped := record{state: "escalated", move: "job_failed", request: "Add a greeting\nscript", why: "toolchain install failed"}
	got = body(stopped)
	for _, w := range []string{"Intent: Add a greeting\n", "Result: escalated (job_failed)", "Why it stopped: toolchain install failed"} {
		if !strings.Contains(got, w) {
			t.Fatalf("%q lacks %q", got, w)
		}
	}

	long := record{state: "canceled", request: strings.Repeat("слово ", 2000), answers: []string{strings.Repeat("x", 500)}}
	got = body(long)
	if n := len([]rune(got)); n > maxBody+1 {
		t.Fatalf("body of %d runes", n)
	}
	for l := range strings.SplitSeq(got, "\n") {
		if n := len([]rune(l)); n > maxLine+20 {
			t.Fatalf("a line of %d runes", n)
		}
	}
}
