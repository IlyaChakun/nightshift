package dispatch

import (
	"strings"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/flow"
)

func TestStatusTextMarksDoneCurrentAndAhead(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 11, 29, 19, 17, 0, 0, time.UTC)
	got := statusText(7, stepOf(flow.Building), since, false)
	want := "*Status of task #7*\n✓ Spec approved, waiting for a free slot\n✱ *Builder writes the code* (since 19:17)\n○ CI checks"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("status text:\n%s\nwant prefix:\n%s", got, want)
	}
	done := statusText(7, stepOf(flow.Released), since, true)
	if strings.Contains(done, "✱") || strings.Contains(done, "○") || !strings.HasSuffix(done, "✓ Смержено") {
		t.Fatalf("a merged task shows every step done:\n%s", done)
	}
	if stepOf(flow.Grilling) != -1 || stepOf(flow.Escalated) != -1 {
		t.Fatal("Lead's and the decision states have no status message")
	}
}
