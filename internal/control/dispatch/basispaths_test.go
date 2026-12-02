package dispatch

import (
	"slices"
	"testing"
)

func TestRepoPath(t *testing.T) {
	for entry, want := range map[string]string{
		"docs/status.md":             "docs/status.md",
		"docs/design.md section 7":   "docs/design.md",
		"docs/design.md § 7":         "docs/design.md",
		"docs/design.md#risks":       "docs/design.md",
		"internal/app/run.go:12":     "internal/app/run.go",
		"internal/app/run.go:12-20":  "internal/app/run.go",
		"internal/app/run.go (lines": "internal/app/run.go",
		"web/":                       "web",
		"go.mod":                     "go.mod",
		"docs/adr/0001-chart.md,":    "docs/adr/0001-chart.md",
		// Not checked: a URL, free text, a path that is not a clean relative one.
		"https://example.com/a.md": "",
		"roadmap README 1.2":       "",
		"PR 16":                    "",
		"the book search":          "",
		"example: the ADR":         "",
		"and/or":                   "",
		"Node.js":                  "",
		"Next.js":                  "",
		"web/app/[id]/page.tsx":    "",
		"docs/Привет.md":           "",
		"notes/a+b.md":             "",
		"~/x.md":                   "",
		"-x.md":                    "",
		"web/app/page.tsx":         "web/app/page.tsx",
		"/etc/passwd.txt":          "",
		"../x.md":                  "",
		"docs/../x.md":             "",
		"":                         "",
	} {
		got, ok := repoPath(entry)
		if (want == "") == ok || got != want {
			t.Errorf("repoPath(%q) = %q, %v; want %q", entry, got, ok, want)
		}
	}
}

func TestNamedPathsReadsTheBasisAndTheSpecOnce(t *testing.T) {
	raw := []byte(`{"basis":{"checked":["docs/status.md","PR 16","docs/prd/x.md"],"inferred":["nope/inferred.md"]},"spec":{"prd_path":"docs/prd/x.md","adr_paths":["docs/adr/0001-a.md"]}}`)
	want := []string{"docs/status.md", "docs/prd/x.md", "docs/adr/0001-a.md"}
	if got := namedPaths(raw); !slices.Equal(got, want) {
		t.Fatalf("namedPaths = %v, want %v", got, want)
	}
	if got := namedPaths([]byte(`not json`)); got != nil {
		t.Fatalf("namedPaths of text = %v", got)
	}
}

func TestOwnDocumentsListsTheRepliesFiles(t *testing.T) {
	raw := []byte(`{"documents":[{"path":"docs/prd/x.md","body":"b"},{"path":"docs/adr/0001-a.md","body":"b"}]}`)
	if got := ownDocuments(raw); !slices.Equal(got, []string{"docs/prd/x.md", "docs/adr/0001-a.md"}) {
		t.Fatalf("ownDocuments = %v", got)
	}
}
