package jobserver

import (
	"strings"
	"testing"
)

// K7 review: the title is cut only at a space, so a token across the cut is left out whole
// instead of keeping a prefix too short for the masker to know.
func TestTitleHeadNeverCutsAToken(t *testing.T) {
	token := "sk-ant-" + strings.Repeat("a", 30)
	long := strings.Repeat("word ", 14) + token // the token starts at rune 70 and crosses 80
	cases := []struct{ in, want string }{
		{"short note", "short note"},
		{long, strings.TrimSpace(strings.Repeat("word ", 14))},
		{strings.Repeat("x", 100), ""},
		{strings.Repeat("y", 80) + " tail", strings.Repeat("y", 80)},
	}
	for _, c := range cases {
		if got := titleHead(c.in); got != c.want {
			t.Errorf("titleHead(%q) = %q, want %q", c.in, got, c.want)
		}
		if strings.Contains(titleHead(c.in), "sk-ant-") {
			t.Errorf("titleHead(%q) keeps part of a token", c.in)
		}
	}
}
