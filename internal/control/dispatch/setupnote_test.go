package dispatch

import (
	"slices"
	"testing"

	"github.com/ilyachakun/nightshift/internal/assurance/policy"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

func TestPinnedTools(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		want []string
	}{
		{"", nil},
		{"# nothing yet\n", nil},
		{"[env]\nGO = \"1\"\n", nil}, // market-brain's mise.toml before PR #17 pinned nothing
		{"[tools]\ngo = \"1.27.4\"\nnode = \"26.14.0\"\n\n[env]\nX = \"1\"\n", []string{"go", "node"}},
		{"[tools]\n# a comment\n\"npm:prettier\" = \"3\"\n", []string{"npm:prettier"}},
	} {
		if got := pinnedTools(tc.doc); !slices.Equal(got, tc.want) {
			t.Errorf("pinnedTools(%q) = %v, want %v", tc.doc, got, tc.want)
		}
	}
}

func TestProtectedWorkReadsPathsInProse(t *testing.T) {
	con, err := policy.NewConstitution([]string{"db/migrations/**"})
	if err != nil {
		t.Fatal(err)
	}
	s := projectSetup{con: con}
	for _, tc := range []struct {
		spec string
		want []string
	}{
		{`{"goal":"Add the "Makefile" target ` + "`verify`" + `.","tasks":[{"title":"chore: pin Go in mise.toml."}]}`, nil}, // not JSON: nothing
		{`{"goal":"Add the Makefile target verify.","tasks":[{"title":"chore: pin Go in (mise.toml)."}]}`, []string{"Makefile", "mise.toml"}},
		{`{"goal":"g","acceptance_criteria":[{"given":"a","when":"b","then":"db/migrations/0001.sql creates the table; ../etc and /tmp are not paths"}]}`, []string{"db/migrations/0001.sql"}},
		{`{"goal":"The protected Makefile change is the owner's","tasks":[{"title":"t"}]}`, nil},
		{`{"goal":"make verify passes in CI","non_goals":["no change to Makefile"]}`, nil},
		{`{"goal":"Unprotected routes get a Makefile target"}`, []string{"Makefile"}},
	} {
		if got := s.protectedWork([]byte(tc.spec)); !slices.Equal(got, tc.want) {
			t.Errorf("protectedWork(%s) = %v, want %v", tc.spec, got, tc.want)
		}
	}
}

// A task split from a spec gets no spec in the Verifier's prompt, unless Lead gave it one of its
// own afterwards (a needs_research return, N18).
func TestSplitTaskIsTheNewestSpec(t *testing.T) {
	ev := func(kinds ...string) []bookdb.BookEvent {
		var out []bookdb.BookEvent
		for _, k := range kinds {
			out = append(out, bookdb.BookEvent{Kind: k})
		}
		return out
	}
	if splitTask(ev(eventLeadSpec)) || !splitTask(ev(eventLeadSpec, eventSpecExpanded)) || splitTask(ev(eventLeadSpec, eventSpecExpanded, eventResearchRequested, eventLeadSpec)) {
		t.Fatal("splitTask")
	}
}
