package dispatch_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/dispatch"
)

// TestCoverageIgnoresReferences: the owner's messages of a live task (2026-12-02, N17) named
// "PR #15" and "задача #1030" as context; a spec that does not repeat them is not a miss, while a
// plain number the owner asked for still is.
func TestCoverageIgnoresReferences(t *testing.T) {
	spec := json.RawMessage(`{"title":"docs: narrow the MVP to phases 1-3","goal":"Only docs/ changes; AGENTS.md stays untouched.","non_goals":["Changing AGENTS.md"],"acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"20-30 reference questions stay open"}],"tasks":[{"id":"T-1","title":"t"}]}`)
	owner := []string{
		"Проверь репозиторий и план перед началом реальной разработки (PR #15 с разбиением roadmap по фазам уже смержен). Без сроков.",
		"AGENTS.md в этом PR не трогай, это защищённый путь, и прошлая задача #1030 на нём застряла. Меняй только docs/.",
		"See acme/web#42, task 77, PR 12, issue #9 and задача 1031; keep 20-30 questions.",
	}
	if got := dispatch.CoverageMisses(owner, spec); len(got) != 0 {
		t.Fatalf("references counted as misses: %q", got)
	}
	if got := dispatch.CoverageMisses([]string{"Show 42 rows, see #15"}, spec); strings.Join(got, "|") != "42" {
		t.Fatalf("got %q, want only 42", got)
	}
	// A word that only starts like a reference keeps its number.
	if got := dispatch.CoverageMisses([]string{"пример 7 строк"}, spec); strings.Join(got, "|") != "7" {
		t.Fatalf("got %q, want 7", got)
	}
}
