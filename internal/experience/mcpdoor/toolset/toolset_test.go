package toolset_test

import (
	"slices"
	"testing"

	"github.com/ilyachakun/nightshift/internal/experience/mcpdoor/toolset"
)

// Every tool is either a read or a decision, and the decisions are exactly the tools that act.
func TestReadsAreTheNonActingTools(t *testing.T) {
	t.Parallel()
	var decisions []string
	for _, name := range toolset.All() {
		if !toolset.Reads(name) {
			decisions = append(decisions, name)
		}
	}
	want := []string{"task_add", "reply", "approve", "edit", "reject", "continue", "revisit", "cancel"}
	if !slices.Equal(decisions, want) {
		t.Fatalf("decision tools %v, want %v", decisions, want)
	}
	if toolset.Reads("nope") {
		t.Error("an unknown tool reads")
	}
}
