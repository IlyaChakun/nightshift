package dispatch

import (
	"testing"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Regression (onboarding of a new tenant, 2026-11-29): an environment failure of a check spent
// Builder rounds until the budget ran out. Only when every open blocking finding is one does the
// task stop for a person instead of going back to Builder.
func TestEnvironmentOnlyFindings(t *testing.T) {
	t.Parallel()
	f := func(rule, severity, status string) bookdb.BookFindingState {
		return bookdb.BookFindingState{RuleID: rule, Severity: severity, Status: status}
	}
	for _, tc := range []struct {
		name  string
		found []bookdb.BookFindingState
		want  int
	}{
		{"none", nil, 0},
		{"environment only", []bookdb.BookFindingState{f("tsc.environment", "block", "open"), f("x.y", "warn", "open"), f("old.failed", "block", "fixed")}, 1},
		{"with a real finding", []bookdb.BookFindingState{f("tsc.environment", "block", "open"), f("lint.failed", "block", "open")}, 0},
	} {
		if got := environmentOnly(tc.found); len(got) != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	if got := environmentOnly([]bookdb.BookFindingState{f("tsc.environment", "block", "open")}); got[0] != "tsc" {
		t.Fatalf("tools = %v", got)
	}
}
