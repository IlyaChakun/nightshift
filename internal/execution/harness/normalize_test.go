package harness

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/schemas"
)

func schemaFile(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := fs.ReadFile(schemas.FS(), name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestValidatingRepairsNearMisses: a result that misses its schema by a detail is repaired and
// passes, so a finished Builder or Verifier run is not thrown away (N17); a real fault still fails.
func TestValidatingRepairsNearMisses(t *testing.T) {
	t.Parallel()
	builder, verdict, lead := schemaFile(t, "builder-result.json"), schemaFile(t, "verdict.json"), schemaFile(t, "lead-reply.json")
	note := `{"kind":"lesson","text":"t","source":"s"}`
	tests := []struct {
		name   string
		schema []byte
		out    string
		want   string // a substring of the repaired output; empty means the error stays
	}{
		{"a long summary is cut", builder, `{"status":"done","summary":"` + strings.Repeat("word ", 400) + `","changed_files":["a.go"]}`, `word…"`},
		{"six notes keep five", builder, `{"status":"done","summary":"s","changed_files":["a.go"],"notes":[` + strings.Repeat(note+",", 5) + note + `]}`, `"notes"`},
		{"a note kind in capitals", builder, `{"status":"done","summary":"s","changed_files":["a.go"],"notes":[{"kind":"Lesson","text":"t","source":"s"}]}`, `"kind":"lesson"`},
		{"a verdict in capitals", verdict, `{"verdict":"Pass","summary":"ok"}`, `"verdict":"pass"`},
		{"an empty optional draft", lead, `{"type":"blocker_or_summary","text":"Done.","draft":""}`, `"text":"Done."`},
		{"a low confidence in capitals", lead, `{"type":"blocker_or_summary","text":"x","basis":{"checked":["a"],"confidence":"Low"}}`, `"confidence":"low"`},
		{"a missing required field stays an error", builder, `{"status":"done","changed_files":["a.go"]}`, ""},
		{"an unknown enum stays an error", verdict, `{"verdict":"maybe","summary":"ok"}`, ""},
		{"an empty required summary stays an error", builder, `{"status":"done","summary":"","changed_files":[]}`, ""},
		{"a pattern string is not cut", lead, `{"type":"blocker_or_summary","text":"x","language":"rus"}`, ""},
		{"a long chat text is not cut", lead, `{"type":"blocker_or_summary","text":"` + strings.Repeat("word ", 130) + `"}`, ""},
		{"the same document, short, is valid (a repair still runs on its enum)", lead, `{"type":"blocker_or_summary","text":"x","spec_ready":true,"understood":"u","basis":{"checked":["a"],"confidence":"High"},"spec":{"title":"t","goal":"g","prd_path":"docs/prd/x.md","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"t"}]},"documents":[{"path":"docs/prd/x.md","body":"word"}]}`, `"body":"word"`},
		{"a document body is not cut", lead, `{"type":"blocker_or_summary","text":"x","spec_ready":true,"understood":"u","basis":{"checked":["a"],"confidence":"high"},"spec":{"title":"t","goal":"g","prd_path":"docs/prd/x.md","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"}],"tasks":[{"id":"T-1","title":"t"}]},"documents":[{"path":"docs/prd/x.md","body":"` + strings.Repeat("word ", 2500) + `"}]}`, ""},
		{"a long evidence item is cut", lead, `{"type":"blocker_or_summary","text":"x","basis":{"checked":["` + strings.Repeat("word ", 20) + `"],"confidence":"high"}}`, `word…"`},
		{"options are not cut", lead, `{"type":"decision_needed","understood":"u","text":"x","options":[{"label":"a"},{"label":"b"},{"label":"c"},{"label":"d"}],"recommended":0}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, err := Validating{Next: stub{RunResult{ExitReason: ExitDone, Output: []byte(tt.out)}}}.Run(t.Context(), RunRequest{OutputSchema: tt.schema})
			if tt.want == "" {
				if !errors.Is(err, ErrInvalidOutput) {
					t.Fatalf("err = %v, want ErrInvalidOutput", err)
				}
				return
			}
			if err != nil || !strings.Contains(string(res.Output), tt.want) {
				t.Fatalf("err = %v, output %s", err, res.Output)
			}
		})
	}
}

func TestCutStaysWithinTheLimit(t *testing.T) {
	t.Parallel()
	for _, s := range []string{strings.Repeat("слово ", 100), strings.Repeat("x", 50)} {
		if got := cutText(s, 20); len([]rune(got)) > 20 || !strings.HasSuffix(got, "…") {
			t.Errorf("cutText(%.10q) = %q", s, got)
		}
	}
	if got := cutText("a b", 20); got != "a b" {
		t.Errorf("a short text changed: %q", got)
	}
}

// TestNormalizeLeavesAValidResultAlone: Normalize runs only on a failed result, and changes nothing
// it does not need to.
func TestNormalizeLeavesAValidResultAlone(t *testing.T) {
	t.Parallel()
	if _, ok := Normalize(schemaFile(t, "verdict.json"), []byte(`{"verdict":"pass","summary":"ok"}`)); ok {
		t.Fatal("a valid result was changed")
	}
}
