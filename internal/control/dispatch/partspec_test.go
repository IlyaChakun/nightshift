package dispatch

import (
	"encoding/json"
	"strings"
	"testing"
)

const twoTaskSpec = `{"title":"feat: CSV export","goal":"Export the report as CSV.",
 "acceptance_criteria":[{"id":"AC-1","given":"a report","when":"asked","then":"a CSV downloads"}],
 "tasks":[{"id":"T-1","title":"feat: writer"},{"id":"T-2","title":"feat: button"}]}`

func TestPartSpecTextNamesTheTask(t *testing.T) {
	got := partSpecText(json.RawMessage(twoTaskSpec), "T-2", 2)
	for _, want := range []string{"This change is T-2, one of the 2 tasks", "Export the report as CSV.", "AC-1", "• T-1: feat: writer", "• T-2 (this task): feat: button"} {
		if !strings.Contains(got, want) {
			t.Fatalf("lacks %q:\n%s", want, got)
		}
	}
}

func TestPartSpecTextMarksOnlyTheTaskList(t *testing.T) {
	spec := `{"title":"t","goal":"g","non_goals":["T-2: no styling"],"tasks":[{"id":"T-1","title":"a"},{"id":"T-2","title":"b"}]}`
	got := partSpecText(json.RawMessage(spec), "T-2", 2)
	if !strings.Contains(got, "• T-2: no styling") || !strings.Contains(got, "• T-2 (this task): b") {
		t.Fatalf("marks:\n%s", got)
	}
}

func TestPartBriefLeavesOutTheCriteria(t *testing.T) {
	got := partBrief(json.RawMessage(twoTaskSpec), "T-2", 2)
	if !strings.Contains(got, "T-2 (feat: button), one of the 2 tasks") || !strings.Contains(got, "Export the report as CSV.") || strings.Contains(got, "AC-1") {
		t.Fatalf("brief: %s", got)
	}
	if partBrief(json.RawMessage(`not json`), "T-2", 2) != "" || partBrief(json.RawMessage(twoTaskSpec), "", 0) != "" {
		t.Fatal("a brief without a spec or a part")
	}
}

func TestIntentText(t *testing.T) {
	long := strings.Repeat("é", maxIntentRunes+5)
	for _, tc := range []struct{ goal, request, want string }{
		{"Export the report\n as CSV.", "ignored", "Intent: Export the report as CSV."},
		{"", "  Add a feature\nwith a test", "Intent: Add a feature"},
		{"", "", ""},
		{"Fixes #12, @alice please check `x`", "", "Intent: `Fixes #12, @alice please check 'x'`"},
		{long, "", "Intent: " + strings.Repeat("é", maxIntentRunes) + "…"},
	} {
		if got := intentText(tc.goal, tc.request); got != tc.want {
			t.Errorf("intentText(%q, %q) = %q, want %q", tc.goal, tc.request, got, tc.want)
		}
	}
	if got := prBody("", "Adds it.\n", ""); got != "Adds it." {
		t.Errorf("no intent: %q", got)
	}
	if got := prBody("Intent: x", "", ""); got != "Intent: x" {
		t.Errorf("no summary: %q", got)
	}
}
