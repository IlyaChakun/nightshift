package dispatch_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/dispatch"
)

// TestCoverageOnRussianPlanningTask replays a planning task in Russian with the shapes of a live run of
// 2026-12-02: five owner messages and the final spec. On that run every new spec went back to Lead
// once and the approved card still ended with "Not found in the spec: 16; 1.2; 4; 1030; MVP;
// adr_paths". Pointers into the spec and the documents ("AC-4", "фазу 1", "разделу 1.2", "Вариант 1"),
// the spec's own field names and a quoted Russian phrase in another case are not misses. What stays is
// the quoted «статус CI», which the English spec says only in translation ("CI status"): the check is
// a floor and cannot translate.
func TestCoverageOnRussianPlanningTask(t *testing.T) {
	var owner []string
	raw, err := os.ReadFile("testdata/coverage-ru-planning/owner.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &owner); err != nil {
		t.Fatal(err)
	}
	spec, err := os.ReadFile("testdata/coverage-ru-planning/spec.json")
	if err != nil {
		t.Fatal(err)
	}
	got := dispatch.CoverageMisses(owner, spec)
	if want := []string{"статус CI"}; !slices.Equal(got, want) {
		t.Fatalf("misses %q, want %q", got, want)
	}
}

// TestCoveragePointersKeepValues: a pointer is dropped, the values beside it and inside names are not.
func TestCoveragePointersKeepValues(t *testing.T) {
	spec := json.RawMessage(`{"title":"t","goal":"g","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"t"}]}`)
	for msg, want := range map[string][]string{
		"Перепиши AC-4 и T-2, вариант 2, фаза 3, разделом 1.2, item 7": nil,
		"see sections 4.1 and option 3":             nil,
		"Перепиши AC-4: лимит 300 строк":            {"300"},
		"step 0.1.4 first":                          {"0.1.4"},
		"keep 12 rows (option 2)":                   {"12"},
		"rename prd_path to prd_file":               {"prd_file"},
		"set not_before to Monday":                  {"not_before"},
		"use flag phase2_rollout":                   {"phase2_rollout"},
		"rename report_section2 to report_section3": {"report_section2", "report_section3"},
		"the «статус» tile":                         {"статус"},
		"Show «Состояние системы»":                  {"Состояние системы"},
		"Контекст в разделе 1.2 README":             nil,
		"speak HTTP 1.1":                            {"1.1", "HTTP"},
		"update README":                             {"README"},
		"see section 3 of the README, README 1.2":   nil,
		"item 3 README 1.2":                         nil,
		"add a CHANGELOG.md 1.4.0 entry":            {"1.4.0", "CHANGELOG.md"},
		"rewrite section 2 of docs/install.md":      {"docs/install.md"},
		"option 2 README":                           {"README"},
	} {
		if got := dispatch.CoverageMisses([]string{msg}, spec); !slices.Equal(got, want) {
			t.Errorf("%q: misses %q, want %q", msg, got, want)
		}
	}
}

// TestCoverageQuoteStems: a quoted phrase in another case matches by stem at a word start; a short word
// or a number matches only a whole word (independent review: «read-only mode» passed inside
// "already commonly used model").
func TestCoverageQuoteStems(t *testing.T) {
	ru := json.RawMessage(`{"title":"t","goal":"already commonly used model; makes the verify step; id 1234567","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c","source_quote":"На «Состоянии системы» хватит версии"}],"tasks":[{"id":"T-1","title":"t"}]}`)
	for msg, want := range map[string][]string{
		"Покажи «Состояние системы»": nil,
		"Use «read-only mode»":       {"read-only mode"},
		"Run «make verify»":          {"make verify"},
		"Keep «123456»":              {"123456"},
	} {
		if got := dispatch.CoverageMisses([]string{msg}, ru); !slices.Equal(got, want) {
			t.Errorf("%q: misses %q, want %q", msg, got, want)
		}
	}
}
