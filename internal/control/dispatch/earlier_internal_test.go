package dispatch

import (
	"slices"
	"strings"
	"testing"
)

// K5: the paths a spec names, for the rules that fired on them before.
func TestSpecPaths(t *testing.T) {
	t.Parallel()
	spec := "Goal: export the report.\n- AC-1: `internal/export/csv.go` writes a header; see docs/prd/csv.md.\n" +
		"- AC-2: web/src/ gets a button (README.md). Not https://example.test/a/b or 1.5 or ../up/x.go or e.g."
	got := specPaths(spec)
	want := []string{"internal/export/csv.go", "docs/prd/csv.md", "web/src/", "README.md"}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("missing %q in %q", w, got)
		}
	}
	for _, bad := range []string{"1.5", "../up/x.go", "up/x.go", "e.g", "example.test/a/b", "https://example.test/a/b"} {
		if slices.Contains(got, bad) {
			t.Errorf("%q taken for a path: %q", bad, got)
		}
	}
}

// K5: the part never passes its word cap, and a cut line says so.
func TestCapWords(t *testing.T) {
	t.Parallel()
	long := "- " + strings.Repeat("word ", 200)
	got := capWords([]string{"- one two", long, "- never shown"}, 150)
	if n := len(strings.Fields(got)); n > 151 || !strings.HasSuffix(strings.TrimSpace(got), "…") || strings.Contains(got, "never shown") {
		t.Fatalf("%d words: %q", n, got)
	}
}
