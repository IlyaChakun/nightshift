package dispatch

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Regression (onboarding of a new tenant, 2026-11-29): CI that the code host refused to start
// went to Builder as a failure, and CI that never started kept the task waiting in checks.
func TestCINotStartedIsNamedForTheOwner(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	task := func(ago time.Duration) bookdb.BookTask {
		return bookdb.BookTask{UpdatedAt: pgtype.Timestamptz{Time: now.Add(-ago), Valid: true}}
	}
	refused := codehost.CIResult{State: codehost.CIFailure, Failing: []string{"verify"}, Detail: "\nverify:\n- .github:0 The job was not started", NotStarted: true, Reported: 1}
	for _, tc := range []struct {
		name string
		res  codehost.CIResult
		ago  time.Duration
		want string
	}{
		{"refused by the account", refused, time.Minute, "billing"},
		{"a real failure", codehost.CIResult{State: codehost.CIFailure, Failing: []string{"verify"}, Detail: "a_test.go:3 boom", Reported: 1}, time.Hour, ""},
		{"silent too long", codehost.CIResult{State: codehost.CIPending}, 31 * time.Minute, "no check reported"},
		{"silent, still early", codehost.CIResult{State: codehost.CIPending}, 10 * time.Minute, ""},
		{"running", codehost.CIResult{State: codehost.CIPending, Reported: 2}, 2 * time.Hour, ""},
	} {
		got := ciNotStarted(tc.res, task(tc.ago), now)
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}
