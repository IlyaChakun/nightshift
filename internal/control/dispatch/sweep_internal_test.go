package dispatch

import (
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Regression (Mac upgrade, 2026-11-29 09:15 UTC): a check task waited 600 s for the only preview
// slot, which an ended task held until the ten-minute sweep. While a task may wait for a slot the
// sweep runs every minute.
func TestTheSweepComesSoonerWhileATaskMayWaitForASlot(t *testing.T) {
	t.Parallel()
	one, zero := 1, 0
	limited := config.Tenant{Name: "example-solo"}
	limited.Capacity.Previews = &one
	off := config.Tenant{Name: "example-solo"}
	off.Capacity.Previews = &zero
	inPreview := []bookdb.BookTask{{ID: 1, State: "released"}, {ID: 2, State: "preview"}}
	building := []bookdb.BookTask{{ID: 2, State: "building"}}
	for _, tc := range []struct {
		name   string
		tenant config.Tenant
		tasks  []bookdb.BookTask
		want   bool
	}{
		{"a limit and a task in preview", limited, inPreview, true},
		{"no task in preview", limited, building, false},
		{"no limit", config.Tenant{Name: "example-solo"}, inPreview, false},
		{"no previews at all", off, inPreview, false},
	} {
		if got := waitsForSlot(tc.tenant, tc.tasks); got != tc.want {
			t.Errorf("%s: waitsForSlot = %v, want %v", tc.name, got, tc.want)
		}
	}
	last := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	if !sweepDue(last, last.Add(time.Minute), true) || sweepDue(last, last.Add(59*time.Second), true) {
		t.Error("while a task waits the sweep is due after one minute")
	}
	if sweepDue(last, last.Add(9*time.Minute), false) || !sweepDue(last, last.Add(10*time.Minute), false) {
		t.Error("otherwise the sweep is due after ten minutes")
	}
	if !sweepDue(time.Time{}, last, false) {
		t.Error("the first sweep of a tenant is due at once")
	}
}
