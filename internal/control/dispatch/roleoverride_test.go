package dispatch

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestParseRoleOverride(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, doc, wantErr string
	}{
		{"empty", "", ""},
		{"both", "instructions: [docs/lead.md]\nskills: [own/audit]\n", ""},
		{"unknown key", "output_schema: schemas/x.json\n", "output_schema"},
		{"limits cannot be changed", "limits: { minutes: 999, tokens: 1 }\n", "limits"},
		{"absolute path", "instructions: [/etc/passwd]\n", "bad instruction path"},
		{"traversal", "instructions: [../x.md]\n", "bad instruction path"},
		{"unclean path", "instructions: [docs/../x.md]\n", "bad instruction path"},
		{"option-like path", "instructions: [-rf]\n", "bad instruction path"},
		{"bad skill id", "skills: ['Own/Audit']\n", "bad skill id"},
		{"skill without set", "skills: [audit]\n", "bad skill id"},
		{"too many", "skills: [a/a, a/b, a/c, a/d, a/e, a/f, a/g, a/h, a/i]\n", "more than 8"},
	} {
		_, err := parseRoleOverride(tc.doc)
		switch {
		case tc.wantErr == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
			t.Errorf("%s: error %v, want %q", tc.name, err, tc.wantErr)
		}
	}
}

// The repository's own role briefs must load: a broken one is skipped whole with only a
// warning in the log, and the factory's roles would then work on this repository without them.
func TestThisRepositorysRoleBriefsLoad(t *testing.T) {
	repo := os.DirFS(filepath.Join("..", "..", ".."))
	files, err := fs.Glob(repo, ".nightshift/roles/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no role briefs under .nightshift/roles: %v", err)
	}
	for _, f := range files {
		doc, err := fs.ReadFile(repo, f)
		if err != nil {
			t.Fatal(err)
		}
		o, err := parseRoleOverride(string(doc))
		if err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if len(o.Instructions) == 0 && len(o.Skills) == 0 {
			t.Errorf("%s adds nothing", f)
		}
		for _, p := range o.Instructions {
			if st, err := fs.Stat(repo, p); err != nil || !st.Mode().IsRegular() {
				t.Errorf("%s names %s, which is not a regular file of the repository", f, p)
			}
		}
	}
}

// Every skill file the repository's brief points at exists.
func TestTheRoleBriefNamesRealSkills(t *testing.T) {
	repo := os.DirFS(filepath.Join("..", "..", ".."))
	brief, err := fs.ReadFile(repo, ".nightshift/roles/repo-skills.md")
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile("`(\\.agents/skills/[a-z-]+/SKILL\\.md)`").FindAllStringSubmatch(string(brief), -1)
	if len(named) == 0 {
		t.Fatal("repo-skills.md names no skill")
	}
	for _, m := range named {
		if _, err := fs.Stat(repo, m[1]); err != nil {
			t.Errorf("repo-skills.md names %s, which does not exist", m[1])
		}
	}
}
