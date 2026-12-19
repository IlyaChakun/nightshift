package summary

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type healthSrc struct {
	alerts    []Alert
	alertsErr error
	prs       []PRActivity
	failed    []string
}

func (h healthSrc) OpenAlerts(context.Context, string) ([]Alert, error) {
	return h.alerts, h.alertsErr
}

func (h healthSrc) OpenPullRequests(context.Context, string) ([]PRActivity, error) {
	return h.prs, nil
}

func (h healthSrc) DefaultBranchFailures(context.Context, string) ([]string, error) {
	return h.failed, nil
}

var now = time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)

func TestHealthNamesOldAlertsIdlePRsAndARedMain(t *testing.T) {
	t.Parallel()
	src := healthSrc{
		alerts: []Alert{
			{Number: 2, Rule: "r/b", Severity: "medium", Path: "b.go", Created: now.Add(-3 * time.Hour)},
			{Number: 1, Rule: "r/a", Severity: "high", Path: "a.go", Created: now.Add(-40 * time.Hour)},
		},
		prs: []PRActivity{
			{Number: 7, Title: "stale", Updated: now.Add(-30 * time.Hour), Draft: true},
			{Number: 8, Title: "fresh", Updated: now.Add(-time.Hour)},
		},
		failed: []string{"verify"},
	}
	out := BuildHealth(t.Context(), src, []string{"o/r"}, now).Format()
	for _, want := range []string{"main is RED: o/r: verify", "2 code-scanning alert(s) open", "#1 high r/a in a.go", "1 pull request(s) idle", "#7 stale (draft)"} {
		if !strings.Contains(out, want) {
			t.Errorf("health lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "#8") {
		t.Errorf("a fresh pull request must not be listed:\n%s", out)
	}
	if strings.Index(out, "#1 high") > strings.Index(out, "#2 medium") {
		t.Errorf("worst alert first:\n%s", out)
	}
}

// Regression (retro 2026-12-19): a pull request labeled parked was listed as idle every
// morning, though no health task touches it.
func TestHealthCountsHeldPRsWithoutListingThem(t *testing.T) {
	t.Parallel()
	src := healthSrc{prs: []PRActivity{
		{Number: 7, Title: "kept", Updated: now.Add(-30 * time.Hour), Labels: []string{"Parked"}},
		{Number: 8, Title: "waits", Updated: now.Add(-30 * time.Hour), Labels: []string{"on-hold"}},
		{Number: 9, Title: "stale", Updated: now.Add(-30 * time.Hour), Labels: []string{"bug"}},
	}}
	h := BuildHealth(t.Context(), src, []string{"o/r"}, now)
	out := h.Format()
	if len(h.Idle) != 1 || h.Held != 2 || !strings.Contains(out, "1 pull request(s) idle for 24 hours or more (2 on hold not listed)") || !strings.Contains(out, "#9 stale") {
		t.Errorf("held pull requests: idle %d, held %d:\n%s", len(h.Idle), h.Held, out)
	}
	if strings.Contains(out, "#7") || strings.Contains(out, "#8") {
		t.Errorf("a held pull request is listed:\n%s", out)
	}
	src.prs = src.prs[:2]
	if out := BuildHealth(t.Context(), src, []string{"o/r"}, now).Format(); !strings.Contains(out, "none idle for 24 hours (2 on hold not listed)") {
		t.Errorf("only held pull requests:\n%s", out)
	}
}

func TestHealthSaysUnknownWhenAPartCannotBeRead(t *testing.T) {
	t.Parallel()
	out := BuildHealth(t.Context(), healthSrc{alertsErr: errors.New("403")}, []string{"o/r"}, now).Format()
	if !strings.Contains(out, "code-scanning alerts: unknown") || strings.Contains(out, "none open") {
		t.Fatalf("an unreadable list must not read as an empty one:\n%s", out)
	}
	if !strings.Contains(out, "main: green") || !strings.Contains(out, "none idle") {
		t.Fatalf("the other signals still report:\n%s", out)
	}
	if BuildHealth(t.Context(), nil, []string{"o/r"}, now) != nil {
		t.Fatal("no source means no health part")
	}
}

func TestDigestAppendsHealth(t *testing.T) {
	t.Parallel()
	h := BuildHealth(t.Context(), healthSrc{}, []string{"o/r"}, now)
	// A healthy factory shows the one-line verdict; a problem adds the detail (TestConclusionSaysWhatToDo).
	if out := (Digest{Health: h}).Format(); !strings.Contains(out, "Main is green") {
		t.Fatalf("digest lacks the health verdict:\n%s", out)
	}
	h.MainFailed = []string{"test"}
	if out := (Digest{Health: h}).Format(); !strings.Contains(out, "Factory health") {
		t.Fatalf("digest lacks health detail:\n%s", out)
	}
}

type plainError struct{}

func (plainError) Error() string {
	return `github: /repos/o/r/code-scanning/alerts: status 403: {"message":"Resource not accessible by integration"}`
}
func (plainError) Reason() string { return "the token has no code-scanning access" }

// Regression (live round 2026-11-29): the digest showed GitHub's raw 403 answer under Factory
// health. It shows one plain line per repository.
func TestHealthGivesAPlainReasonNotTheRawAnswer(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 29, 7, 0, 0, 0, time.UTC)
	out := BuildHealth(t.Context(), healthSrc{alertsErr: plainError{}}, []string{"o/r", "o/s"}, now).Format()
	want := "code-scanning alerts: unknown (o/r: the token has no code-scanning access; o/s: the token has no code-scanning access)"
	if !strings.Contains(out, want) || strings.Contains(out, "{") {
		t.Errorf("want %q:\n%s", want, out)
	}
	long := BuildHealth(t.Context(), healthSrc{alertsErr: errors.New(strings.Repeat("x", 500) + "\nsecond line")}, []string{"o/r"}, now).Format()
	if strings.Contains(long, "second line") || strings.Contains(long, strings.Repeat("x", maxReason+1)) {
		t.Errorf("a reason without a plain form must be one cut line:\n%s", long)
	}
}
