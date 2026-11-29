package check_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/assurance/check"
)

const oneResult = `printf '%s' '{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"t"}},"results":[{"ruleId":"R1","level":"error","message":{"text":"bad"}}]}]}' > "$NIGHTSHIFT_SARIF"; exit 1`

func run(t *testing.T, o check.Options) check.Report {
	t.Helper()
	o.Dir, o.Out = t.TempDir(), filepath.Join(t.TempDir(), "out")
	r, err := check.Run(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRunReportsNewFindings(t *testing.T) {
	r := run(t, check.Options{Tools: []check.Tool{{Name: "lint", Command: oneResult, Category: "code"}}})
	if len(r.New) != 1 || r.New[0].RuleID != "t.r1" || !check.Blocking(r.New) {
		t.Fatalf("report: %+v", r)
	}
}

func TestRunSkipsBaselineFindings(t *testing.T) {
	first := run(t, check.Options{Tools: []check.Tool{{Name: "lint", Command: oneResult, Category: "code"}}})
	r := run(t, check.Options{Baseline: first.All, Tools: []check.Tool{{Name: "lint", Command: oneResult, Category: "code"}}})
	if len(r.All) != 1 || len(r.New) != 0 {
		t.Fatalf("an old violation must not block: %+v", r)
	}
}

func TestRunTurnsFailuresIntoFindings(t *testing.T) {
	r := run(t, check.Options{
		Verify: "echo tests broke; exit 3",
		Tools: []check.Tool{
			{Name: "quiet", Command: "true", Category: "code"},
			{Name: "junk", Command: "echo nope > $NIGHTSHIFT_SARIF", Category: "security"},
		},
	})
	if len(r.New) != 2 || r.New[0].RuleID != "verify.failed" || r.New[1].RuleID != "junk.failed" {
		t.Fatalf("report: %+v", r.New)
	}
}

func TestRunRejectsUnsafeToolName(t *testing.T) {
	_, err := check.Run(t.Context(), check.Options{Dir: t.TempDir(), Out: t.TempDir(), Tools: []check.Tool{{Name: "../x", Command: "true"}}})
	if err == nil {
		t.Fatal("tool name with a path was accepted")
	}
}

func TestRunStopsOnTimeout(t *testing.T) {
	r := run(t, check.Options{Verify: "sleep 5", Timeout: 100 * time.Millisecond})
	if len(r.New) != 1 || r.New[0].RuleID != "verify.failed" {
		t.Fatalf("report: %+v", r)
	}
}

func TestReportCompleteness(t *testing.T) {
	const report = `printf '%s' '{"version":"2.1.0","runs":[]}' > "$NIGHTSHIFT_SARIF"`
	for _, tc := range []struct {
		verify  string
		want    bool
		reports int
	}{{"", true, 0}, {report, true, 1}, {report + "; exit 2", false, 1}} {
		if got := run(t, check.Options{Verify: tc.verify}); got.Complete != tc.want || len(got.New) != 0 || len(got.SARIFSteps) != tc.reports {
			t.Errorf("verify %q: report %+v, want complete=%t with no findings", tc.verify, got, tc.want)
		}
	}
}

// Regression (onboarding of a new tenant, 2026-11-29): "npm ERR! canceled" went back to Builder
// as a code finding. It still blocks, under a rule that says the environment failed.
func TestRunMarksAnEnvironmentFailure(t *testing.T) {
	r := run(t, check.Options{Tools: []check.Tool{
		{Name: "tsc", Command: "echo 'npm ERR! canceled' >&2; exit 1", Category: "code"},
		{Name: "lint", Command: "echo 'a.ts:1 bad'; exit 1", Category: "code"},
	}})
	if len(r.New) != 2 || r.New[0].RuleID != "tsc"+check.EnvironmentSuffix || r.New[0].Category != "process" || r.New[1].RuleID != "lint.failed" || !check.Blocking(r.New) {
		t.Fatalf("report: %+v", r.New)
	}
}

// Review regression: a failing test suite that prints a network error is the patch's failure.
func TestATestSuitesOwnNetworkErrorIsTheCodes(t *testing.T) {
	r := run(t, check.Options{Verify: "echo 'connect ECONNREFUSED 127.0.0.1:3000'; echo 'getaddrinfo ENOTFOUND api'; echo '1 failing'; exit 1"})
	if len(r.New) != 1 || r.New[0].RuleID != "verify.failed" {
		t.Fatalf("report: %+v", r.New)
	}
	r = run(t, check.Options{Verify: "echo 'npm ERR! canceled' >&2; exit 1"})
	if len(r.New) != 1 || r.New[0].RuleID != "verify"+check.EnvironmentSuffix {
		t.Fatalf("report: %+v", r.New)
	}
}
