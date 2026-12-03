package dispatch

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDecisionsSection(t *testing.T) {
	many := make([]string, 0, 12)
	for range 12 {
		many = append(many, "x")
	}
	raw, _ := json.Marshal(map[string]any{"decisions": many})
	long := strings.Repeat("é", maxDecisionRunes+5)
	for _, tc := range []struct {
		name, handoff, want string
	}{
		{"none", ``, ""},
		{"not json", `not json`, ""},
		{"no decisions", `{"done":["a"]}`, ""},
		{"blank lines only", `{"decisions":["  ",""]}`, ""},
		{"two", `{"decisions":["No money library: math/big, because cents round once","src/gen\nignored by eslint"]}`,
			"Technical decisions:\n- No money library: math/big, because cents round once\n- src/gen ignored by eslint"},
		{"mention and issue", "{\"decisions\":[\"fixes #12 for @alice with `x`\"]}", "Technical decisions:\n- `fixes #12 for @alice with 'x'`"},
		{"long", `{"decisions":["` + long + `"]}`, "Technical decisions:\n- " + strings.Repeat("é", maxDecisionRunes) + "…"},
		{"capped", string(raw), "Technical decisions:\n" + strings.Repeat("- x\n", maxDecisionLines) + "- 2 more in the task's handoff"},
	} {
		if got := decisionsSection(json.RawMessage(tc.handoff)); got != tc.want {
			t.Errorf("%s: decisionsSection = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := prBody("Intent: x", "Adds it.", "Technical decisions:\n- a"); got != "Intent: x\n\nAdds it.\n\nTechnical decisions:\n- a" {
		t.Errorf("prBody with decisions: %q", got)
	}
	if got := prBody("", "", "Technical decisions:\n- a"); got != "Technical decisions:\n- a" {
		t.Errorf("prBody decisions only: %q", got)
	}
}
