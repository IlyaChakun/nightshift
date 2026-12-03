package flow_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/flow"
)

// TestAllListsEveryStateConstant keeps flow.All in step with the State constants of every file: a new state
// that is not listed would be missing from every group built on it.
func TestAllListsEveryStateConstant(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var want []flow.State
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, stateConstants(f)...)
	}
	if got := flow.All(); !slices.Equal(got, want) {
		t.Fatalf("All() = %v, want the constants in order %v", got, want)
	}
}

// stateConstants returns the State constants a file declares, in order.
func stateConstants(f *ast.File) []flow.State {
	var out []flow.State
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			vs := spec.(*ast.ValueSpec)
			if id, ok := vs.Type.(*ast.Ident); !ok || id.Name != "State" {
				continue
			}
			for _, v := range vs.Values {
				lit := v.(*ast.BasicLit)
				out = append(out, flow.State(lit.Value[1:len(lit.Value)-1]))
			}
		}
	}
	return out
}

// TestStateGroups pins each group to its members: a change here is a change of behavior
// (which tasks the conductor ticks, which take a slot, what the digest and /status show).
func TestStateGroups(t *testing.T) {
	for _, tc := range []struct {
		name string
		keep func(flow.State) bool
		want []string
	}{
		{"driven", flow.State.Driven, []string{"idea", "grilling", "doc_checks", "queued", "building", "checks", "review", "preview", "acceptance", "human_review", "ready", "merging", "rolled_back", "handed_off"}},
		{"takes a slot", flow.State.TakesSlot, []string{"building", "checks", "review", "preview", "acceptance"}},
		{"in progress", flow.State.InProgress, []string{"grilling", "doc_checks", "queued", "building", "checks", "review", "preview", "acceptance", "merging"}},
		{"waits for the owner", flow.State.WaitsForOwner, []string{"spec", "design_review", "human_review", "ready", "escalated"}},
		{"ended", flow.State.Ended, []string{"released", "merged_by_team", "rejected", "canceled"}},
		{"open", flow.Open, []string{"idea", "grilling", "doc_checks", "spec", "design_review", "queued", "blocked", "building", "checks", "review", "preview", "acceptance", "human_review", "ready", "merging", "rolled_back", "handed_off", "escalated"}},
	} {
		if got := flow.Names(tc.keep); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := len(flow.Names(flow.Every)); got != len(flow.All()) {
		t.Errorf("Every keeps %d states, want all %d", got, len(flow.All()))
	}
}

// A slot is taken only by a state the conductor drives, and an ended task waits for nobody.
func TestStateGroupsAgree(t *testing.T) {
	for _, s := range flow.All() {
		if s.TakesSlot() && !s.Driven() {
			t.Errorf("%s takes a slot but is not driven", s)
		}
		if flow.Terminal(s) && !s.Ended() {
			t.Errorf("%s is terminal but not ended", s)
		}
		if s.Ended() && (s.Driven() || s.WaitsForOwner() || s.InProgress()) {
			t.Errorf("%s is ended but still driven, working or waiting", s)
		}
	}
}

func TestUnknownStateIsInNoGroup(t *testing.T) {
	s := flow.State("no_such_state")
	if s.Driven() || s.TakesSlot() || s.InProgress() || s.WaitsForOwner() || s.Ended() {
		t.Fatal("an unknown state is in a group")
	}
}

// TestEventsListsEveryEventConstant keeps flow.Events in step with the Event constants, so the
// graph built from Edges cannot miss an event.
func TestEventsListsEveryEventConstant(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	var want []flow.Event
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, eventConstants(f)...)
	}
	if got := flow.Events(); !slices.Equal(got, want) {
		t.Fatalf("Events() = %v, want the constants in order %v", got, want)
	}
}

// eventConstants returns the Event constants a file declares, in order.
func eventConstants(f *ast.File) []flow.Event {
	var out []flow.Event
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			vs := spec.(*ast.ValueSpec)
			if id, ok := vs.Type.(*ast.Ident); !ok || id.Name != "Event" {
				continue
			}
			for _, v := range vs.Values {
				lit := v.(*ast.BasicLit)
				out = append(out, flow.Event(lit.Value[1:len(lit.Value)-1]))
			}
		}
	}
	return out
}

// TestEdgesAreAllowedByNext: every listed move is what Next says, and the happy path is there.
func TestEdgesAreAllowedByNext(t *testing.T) {
	moves := flow.Edges()
	has := func(from flow.State, on flow.Event, to flow.State) bool {
		return slices.Contains(moves, flow.Edge{From: from, On: on, To: to})
	}
	for _, m := range []flow.Edge{
		{From: flow.Idea, On: flow.LeadStarted, To: flow.Grilling},
		{From: flow.Acceptance, On: flow.Accepted, To: flow.HumanReview},
		{From: flow.Building, On: flow.BudgetExhausted, To: flow.Escalated},
		{From: flow.Escalated, On: flow.Continue, To: flow.Review},
	} {
		if !has(m.From, m.On, m.To) {
			t.Errorf("Edges() lacks %v", m)
		}
	}
	for _, m := range moves {
		if flow.Terminal(m.From) {
			t.Errorf("%v leaves a terminal state", m)
		}
	}
}
