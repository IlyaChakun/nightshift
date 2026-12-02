package dispatch_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/dispatch"
)

// TestCoverageOnLiveTask1038 replays the owner's five messages and the final spec of market-brain task
// 1038 (2026-12-02). On that run every new spec went back to Lead once and the approved card still
// ended with "Not found in the spec: 16; 1.2; 4; 1030; MVP; adr_paths". Pointers into the spec and the
// documents ("AC-4", "фазу 1", "разделу 1.2", "Вариант 1"), the spec's own field names and a quoted
// Russian phrase in another case are not misses. What stays is the quoted «статус CI», which the
// English spec says only in translation ("CI status"): the check is a floor and cannot translate.
func TestCoverageOnLiveTask1038(t *testing.T) {
	var owner []string
	raw, err := os.ReadFile("testdata/coverage-1038/owner.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &owner); err != nil {
		t.Fatal(err)
	}
	spec, err := os.ReadFile("testdata/coverage-1038/spec.json")
	if err != nil {
		t.Fatal(err)
	}
	got := dispatch.CoverageMisses(owner, spec)
	if want := []string{"статус CI"}; !slices.Equal(got, want) {
		t.Fatalf("misses %q, want %q", got, want)
	}
}

// TestCoveragePointersKeepValues: a pointer is dropped, the values beside it are not.
func TestCoveragePointersKeepValues(t *testing.T) {
	spec := json.RawMessage(`{"title":"t","goal":"g","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"t"}]}`)
	for msg, want := range map[string][]string{
		"Перепиши AC-4 и T-2, вариант 2, фаза 3, раздел 1.2, item 7": nil,
		"Перепиши AC-4: лимит 300 строк":                             {"300"},
		"step 0.1.4 first":            {"0.1.4"},
		"keep 12 rows (option 2)":     {"12"},
		"rename prd_path to prd_file": {"prd_file"},
		"the «статус» tile":           {"статус"},
		"Show «Состояние системы»":    {"Состояние системы"},
	} {
		if got := dispatch.CoverageMisses([]string{msg}, spec); !slices.Equal(got, want) {
			t.Errorf("%q: misses %q, want %q", msg, got, want)
		}
	}
	// A quoted phrase in another case matches by stem.
	ru := json.RawMessage(`{"title":"t","goal":"g","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c","source_quote":"На «Состоянии системы» хватит версии"}],"tasks":[{"id":"T-1","title":"t"}]}`)
	if got := dispatch.CoverageMisses([]string{"Покажи «Состояние системы»"}, ru); len(got) != 0 {
		t.Errorf("a quoted phrase in another case is a miss: %q", got)
	}
}
