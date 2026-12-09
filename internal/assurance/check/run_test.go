package check_test

import (
	"os"
	"path/filepath"
	"strings"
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

// A package that fails early scrolls out of the end of the output when the others print after
// it: the finding keeps the lines that name the failure (task 1080 of 2026-12-09 showed Builder
// a bare "FAIL").
func TestFailureKeepsTheFailingLines(t *testing.T) {
	r := run(t, check.Options{Verify: `echo "--- FAIL: TestScenariosWithFaults (0.00s)"; printf 'FAIL\texample/pkg/dispatch\t0.021s\n'; i=0; while [ $i -lt 200 ]; do printf 'ok  \texample/pkg/number%d\t0.01s\n' $i; i=$((i+1)); done; echo FAIL; exit 1`})
	if len(r.New) != 1 || r.New[0].RuleID != "verify.failed" {
		t.Fatalf("report: %+v", r.New)
	}
	msg := r.New[0].Message
	for _, want := range []string{"--- FAIL: TestScenariosWithFaults", "FAIL\texample/pkg/dispatch", "number199", "\nFAIL"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the finding lacks %q:\n%s", want, msg)
		}
	}
	if len(msg) > 2000 {
		t.Errorf("the finding is %d bytes, over the message limit", len(msg))
	}
	short := run(t, check.Options{Verify: "echo tests broke; exit 3"}).New[0].Message
	if strings.Contains(short, "failing lines") || !strings.Contains(short, "tests broke") {
		t.Errorf("a short output is kept as it is: %q", short)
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

// A tool of a stack in a subdirectory runs there, and its findings point into the worktree:
// the same rule in two directories is two findings.
func TestAToolRunsInItsDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"api", "web"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	withPath := `printf '{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"t"}},"results":[{"ruleId":"R1","message":{"text":"bad in %s"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"main.go"}}}]}]}]}' "$(basename "$PWD")" > "$NIGHTSHIFT_SARIF"`
	same := `printf '{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"t"}},"results":[{"ruleId":"R1","message":{"text":"bad"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"x.go"}}}]}]}]}' > "$NIGHTSHIFT_SARIF"`
	r, err := check.Run(t.Context(), check.Options{Dir: dir, Out: filepath.Join(t.TempDir(), "out"), Tools: []check.Tool{
		{Name: "lint-api", Command: withPath, Category: "code", Dir: "api"},
		{Name: "same-api", Command: same, Category: "code", Dir: "api"},
		{Name: "same-web", Command: same, Category: "code", Dir: "web"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.New) != 3 || r.New[0].Message != "bad in api" || r.New[0].Location.Path != "api/main.go" || r.New[2].Location.Path != "web/x.go" {
		t.Fatalf("findings: %+v", r.New)
	}
	if r.New[1].Fingerprint == r.New[2].Fingerprint {
		t.Fatal("the same finding in api/ and web/ has one fingerprint, so one of them would hide the other")
	}
}

func TestRunRejectsADirectoryOutsideTheWorktree(t *testing.T) {
	for _, d := range []string{"../x", "/tmp"} {
		_, err := check.Run(t.Context(), check.Options{Dir: t.TempDir(), Out: t.TempDir(), Tools: []check.Tool{{Name: "x", Command: "true", Dir: d}}})
		if err == nil {
			t.Errorf("directory %q was accepted", d)
		}
	}
}

// Review of J12: a patch that turns a stack's directory into a symlink must not let the tool
// check other code and pass.
func TestAToolDirectoryThatIsASymlinkFails(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(dir, "api")); err != nil {
		t.Fatal(err)
	}
	r, err := check.Run(t.Context(), check.Options{Dir: dir, Out: filepath.Join(t.TempDir(), "out"), Tools: []check.Tool{{Name: "x", Command: "true", Category: "code", Dir: "api"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.New) != 1 || r.New[0].RuleID != "x.failed" || r.Complete {
		t.Errorf("report %+v, want one blocking x.failed", r)
	}
	// A patch that deleted the module leaves its tool nothing to do, not a finding Builder cannot fix.
	r, err = check.Run(t.Context(), check.Options{Dir: dir, Out: filepath.Join(t.TempDir(), "out"), Tools: []check.Tool{{Name: "x", Command: "false", Category: "code", Dir: "gone"}}})
	if err != nil || len(r.New) != 0 || !r.Complete {
		t.Errorf("deleted directory: report %+v (%v), want nothing", r, err)
	}
}

// A stack tool that could not install the project's dependencies blocks as the environment's.
func TestMissingDependenciesAreTheEnvironments(t *testing.T) {
	r := run(t, check.Options{Tools: []check.Tool{{Name: "tsc", Command: `echo "npm error code EUSAGE"; echo "` + check.DependenciesMissing + `"; exit 1`, Category: "code"}}})
	if len(r.New) != 1 || r.New[0].RuleID != "tsc"+check.EnvironmentSuffix {
		t.Fatalf("report: %+v", r.New)
	}
}
