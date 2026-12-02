package leadreply

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/customization/config"
)

func TestCheck(t *testing.T) {
	v := config.NewValidator()
	long := strings.Repeat("word ", 61)
	tests := []struct {
		name, raw, wantErr string
	}{
		{"summary", `{"type":"blocker_or_summary","text":"Done, the PR is up."}`, ""},
		{"decision", `{"type":"decision_needed","understood":"The owner wants the change described in the task.","text":"Pick one.","options":[{"label":"A"},{"label":"B"}],"recommended":1,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"}}`, ""},
		{"question without understood", `{"type":"question","text":"Which?","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"}}`, "carries `understood`"},
		{"understood too long is cut, not refused", `{"type":"blocker_or_summary","text":"x","understood":"` + strings.Repeat("word ", 26) + `"}`, ""},
		{"understood of 24 long words", `{"type":"blocker_or_summary","text":"x","understood":"The owner wants nightly reporting exports converted automatically into downloadable spreadsheets, including archived historical records, filtered columns, localized currency formatting, timezone conversions, consistent pagination."}`, ""},
		{"a little over the text limit passes", `{"type":"blocker_or_summary","text":"` + long + `"}`, ""},
		{"far over the text limit", `{"type":"blocker_or_summary","text":"` + strings.Repeat("word ", 76) + `"}`, "the text is 76 words, the limit is 60; cut 16"},
		{"decision without options", `{"type":"decision_needed","understood":"The owner wants the change described in the task.","text":"Pick one."}`, "needs two or three options"},
		{"recommendation out of range", `{"type":"decision_needed","understood":"The owner wants the change described in the task.","text":"Pick.","options":[{"label":"A"},{"label":"B"}],"recommended":2,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"}}`, "points at no option"},
		{"summary with options", `{"type":"blocker_or_summary","text":"x","options":[{"label":"A"},{"label":"B"}]}`, "carries no options"},
		{"recommendation without basis", `{"type":"decision_needed","understood":"The owner wants the change described in the task.","text":"Pick.","options":[{"label":"A"},{"label":"B"}],"recommended":0}`, "needs a basis"},
		{"nothing checked", `{"type":"decision_needed","understood":"The owner wants the change described in the task.","text":"Pick.","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":[],"confidence":"medium"}}`, "names nothing"},
		{"low confidence", `{"type":"decision_needed","understood":"The owner wants the change described in the task.","text":"Pick.","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":["x"],"confidence":"low"}}`, "confidence is low"},
		{"low confidence without a recommendation is honest", `{"type":"blocker_or_summary","text":"I could not open the vendor docs.","basis":{"checked":["roles/lead.md"],"inferred":["the API shape"],"confidence":"low"}}`, ""},
		{"low confidence with a spec", `{"type":"blocker_or_summary","text":"Ready.","spec_ready":true,"understood":"The owner wants the change described in the task.","basis":{"checked":["x"],"confidence":"low"},"spec":{"title":"CSV export","goal":"Export.","prd_path":"docs/prd/csv.md","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"Add"}]}}`, "confidence is low"},
		{"a long basis is fitted on the card, not refused", `{"type":"decision_needed","understood":"The owner wants the change described in the task.","text":"Pick.","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":["` + strings.Repeat("a b ", 13) + `"],"confidence":"high"}}`, ""},
		{"spec without basis", `{"type":"blocker_or_summary","text":"Ready.","spec_ready":true,"understood":"The owner wants the change described in the task.","spec":{"title":"CSV export","goal":"Export.","prd_path":"docs/prd/csv.md","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"Add"}]}}`, "needs a basis"},
		{"basis without recommendation is checked too", `{"type":"blocker_or_summary","text":"x","basis":{"checked":[],"confidence":"high"}}`, "names nothing"},
		{"question with a draft", `{"type":"question","understood":"The owner wants the change described in the task.","text":"Which?","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"draft":"Decided: mocks only.\nProposed: phase 1 is the skeleton.\nOpen: where it runs."}`, ""},
		{"draft too long", `{"type":"question","understood":"The owner wants the change described in the task.","text":"Which?","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"draft":"` + strings.Repeat("word ", 126) + `"}`, "the draft is 126 words"},
		{"draft of too many lines", `{"type":"question","understood":"The owner wants the change described in the task.","text":"Which?","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"draft":"` + strings.Repeat("a\\n", 10) + `b"}`, "the draft is 11 lines"},
		{"blank draft (review of #524)", `{"type":"question","understood":"The owner wants the change described in the task.","text":"Which?","options":[{"label":"A"},{"label":"B"}],"recommended":0,"basis":{"checked":["docs/design.md section 7"],"confidence":"high"},"draft":" \n "}`, "the draft is empty"},
		{"draft with a spec", `{"type":"blocker_or_summary","text":"Ready.","draft":"x","spec_ready":true,"understood":"The owner wants the change described in the task.","basis":{"checked":["x"],"confidence":"high"},"spec":{"title":"CSV export","goal":"Export.","prd_path":"docs/prd/csv.md","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"Add"}]}}`, "a draft belongs to a clarifying message"},
		{"not in the schema", `{"type":"chitchat","text":"hi"}`, "lead reply"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Check(v, []byte(tt.raw))
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// TestCheckExpectGradesAskVersusSpec: a vague case must get a question, a clear one a spec, and
// a typo in the case is an error, not a case nobody can win.
func TestCheckExpectGradesAskVersusSpec(t *testing.T) {
	ask := Reply{Type: "question"}
	spec := Reply{Type: "blocker_or_summary", SpecReady: true}
	for name, tc := range map[string]struct {
		expect  string
		r       Reply
		wantErr bool
	}{
		"no expectation":      {"", spec, false},
		"ask, asked":          {"ask", ask, false},
		"ask, got a spec":     {"ask", spec, true},
		"ask, got a summary":  {"ask", Reply{Type: "blocker_or_summary"}, true},
		"spec, got a spec":    {"spec", spec, false},
		"spec, asked instead": {"spec", ask, true},
		"answer, a summary":   {"answer", Reply{Type: "blocker_or_summary"}, false},
		"answer, got a spec":  {"answer", spec, true},
		"answer, asked":       {"answer", ask, true},
		"typo":                {"specs", spec, true},
	} {
		if err := CheckExpect(tc.expect, tc.r); (err != nil) != tc.wantErr {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestCheckCorrection: a corrected value must reach the spec and the memory, and the old one must
// leave both; a non-goal may still name it.
func TestCheckCorrection(t *testing.T) {
	reply := func(goal, nonGoal, memory string) []byte {
		return []byte(`{"spec":{"goal":"` + goal + `","non_goals":["` + nonGoal + `"]},"memory":[{"text":"` + memory + `"}]}`)
	}
	keep, drop := []string{"5000 rows"}, []string{"500 rows per file"}
	for name, tc := range map[string]struct {
		raw  []byte
		want string // empty: passes
	}{
		"updated":                 {reply("5000 rows per file", "the old 500 rows per file", "limit 5000 rows per file"), ""},
		"new value lost":          {reply("a CSV export", "x", "limit 5000 rows"), "lost"},
		"old value in the spec":   {reply("5000 rows, not 500 rows per file", "x", "limit 5000 rows"), "still carries the old"},
		"old value in memory":     {reply("5000 rows per file", "x", "limit 500 rows per file"), "memory"},
		"memory omitted":          {[]byte(`{"spec":{"goal":"5000 rows per file"}}`), "memory lost"},
		"escaped text":            {[]byte(`{"spec":{"goal":"5000 rows \u0026 more"},"memory":[{"text":"5000 rows"}]}`), ""},
		"no spec in the reply":    {[]byte(`{"text":"ok"}`), "no spec"},
		"case is not significant": {reply("5000 ROWS per file", "x", "Limit 5000 Rows"), ""},
	} {
		err := CheckCorrection(tc.raw, keep, drop)
		if (tc.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
}

func TestCheckSpec(t *testing.T) {
	reply := []byte(`{"spec":{"merge":"factory","goal":"Ship it.","adr_paths":["docs/adr/0001-Chart-Library.md"],"tasks":[{"id":"T-1","title":"Add the page"}]},"documents":[{"path":"docs/prd/x.md","body":"b"}]}`)
	for name, c := range map[string]struct {
		has, lacks []SpecRule
		want       string // part of the error, empty for a pass
	}{
		"text, any case":           {has: []SpecRule{{Match: "ship IT"}}},
		"pattern in a field":       {has: []SpecRule{{In: "adr_paths", Match: `re:chart-library`}}},
		"two fields":               {has: []SpecRule{{In: "tasks,documents", Match: "re:docs/prd"}}},
		"missing text":             {has: []SpecRule{{In: "tasks", Match: "xlsx"}}, want: `tasks lacks "xlsx"`},
		"forbidden text":           {lacks: []SpecRule{{In: "goal", Match: "ship"}}, want: `goal carries "ship"`},
		"forbidden in another one": {lacks: []SpecRule{{In: "tasks", Match: "ship"}}},
		"unknown field":            {has: []SpecRule{{In: "taskz", Match: "a"}}, want: `no field "taskz"`},
		"left-out field is empty":  {lacks: []SpecRule{{In: "non_goals", Match: "x"}}},
		"left-out field has none":  {has: []SpecRule{{In: "non_goals", Match: "x"}}, want: `non_goals lacks "x"`},
		"empty match":              {has: []SpecRule{{In: "tasks"}}, want: "no match"},
		"no rules":                 {want: "needs spec_has"},
		"broken pattern":           {lacks: []SpecRule{{Match: "re:("}}, want: "pattern"},
	} {
		t.Run(name, func(t *testing.T) {
			err := CheckSpec(reply, c.has, c.lacks)
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
	if err := CheckSpec([]byte(`{"type":"question"}`), nil, nil); err == nil {
		t.Error("a reply with no spec passed")
	}
}
