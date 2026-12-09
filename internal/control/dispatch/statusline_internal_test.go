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
	got := statusText(7, stepOf(flow.Building), since, false, markWorking, true)
	want := "*Status of task #7*\n✓ Spec approved, waiting for a free slot\n✱ *Builder writes the code* (since 19:17 UTC)\n○ CI checks"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("status text:\n%s\nwant prefix:\n%s", got, want)
	}
	done := statusText(7, stepOf(flow.Released), since, true, markWorking, true)
	if strings.Contains(done, "✱") || strings.Contains(done, "○") || !strings.HasSuffix(done, "✓ Смержено") {
		t.Fatalf("a merged task shows every step done:\n%s", done)
	}
	if stepOf(flow.Grilling) != -1 || stepOf(flow.Escalated) != -1 {
		t.Fatal("Lead's and the decision states have no status message")
	}
}

// Owner, 2026-11-29: an escalated task still read "✱ Builder writes the code". A paused status
// shows the step it stopped at as waiting for the owner.
func TestAPausedStatusShowsTheOwnersTurn(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 11, 29, 20, 27, 0, 0, time.UTC)
	got := statusText(7, stepOf(flow.Building), since, true, markPaused, true)
	want := "✓ Спека одобрена, ждёт очереди\n⏸ *Ждёт вашего решения* (шаг «Builder пишет код», с 20:27 UTC)\n○ Проверки CI"
	if !strings.Contains(got, want) || strings.Contains(got, "✱") {
		t.Fatalf("paused status:\n%s", got)
	}
}

// Review of #536: a merged change whose release failed has no buttons; its status says a person
// fixes it, not that it waits for a decision. A task no person reviewed leaves out their step.
func TestAManualFixStatusAndNoPersonStep(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 11, 29, 21, 5, 0, 0, time.UTC)
	got := statusText(7, stepOf(flow.Merging), since, false, markManual, false)
	if !strings.Contains(got, "⚠ *Merged, but the release failed: it needs a manual fix* (at \"Merge\", since 21:05 UTC)") || strings.Contains(got, "Waits for your decision") || strings.Contains(got, "person's Approve") {
		t.Fatalf("manual-fix status:\n%s", got)
	}
}

// Live round of 2026-12-09: "Waits for a person's Promote before local (since 10:51)" named no
// zone. Every "since" of the status message names the tenant's zone, as the digest does.
func TestEveryStatusTimeNamesItsZone(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 12, 9, 10, 51, 0, 0, time.FixedZone("CET", 3600))
	for name, got := range map[string]string{
		"step":   statusText(7, stepOf(flow.Building), since, false, markWorking, true),
		"paused": statusText(7, stepOf(flow.Building), since, false, markPaused, true),
		"manual": statusText(7, stepOf(flow.Merging), since, false, markManual, false),
		"wait":   waitLine("local", since, false),
		"closed": closedText(7, flow.Grilling, since, false),
		"cancel": closedText(7, flow.Canceled, since, true),
	} {
		if !strings.Contains(got, "10:51 CET") {
			t.Errorf("%s: the time names no zone:\n%s", name, got)
		}
	}
}
