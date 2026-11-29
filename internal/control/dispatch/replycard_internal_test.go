package dispatch

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/leadreply"
	"github.com/ilyachakun/nightshift/internal/customization/config"
)

// Regression (owner, 2026-11-29): clarifying cards were run-on text with no structure, and a spec
// card ran its criteria into one paragraph ("[Lead's addition]AC-6"). The draft shows under the
// text with a bold label, and every criterion, non-goal and task is its own line.
func TestCardsShowStructure(t *testing.T) {
	t.Parallel()
	r, err := leadreply.Check(config.NewValidator(), []byte(`{"type":"question","understood":"An MVP plan by phases.","text":"Yes, the roadmap has versions. Next: where does phase 1 end?","draft":"Decided: mocks only.\nOpen: the end of phase 1.","options":[{"label":"Export"},{"label":"List"}],"recommended":0,"basis":{"checked":["docs/roadmap.md"],"confidence":"high"}}`))
	if err != nil {
		t.Fatal(err)
	}
	ru := replyWithOptions(r, labelsFor(true))
	if !strings.Contains(ru, "versions. Next: where does phase 1 end?\n_Я понял так: An MVP plan by phases._\n\n*Черновик*\nDecided: mocks only.\nOpen: the end of phase 1.\n\n1. Export") {
		t.Errorf("the draft is not a block of its own under the text:\n%s", ru)
	}
	spec := specText([]byte(`{"title":"docs: plan","goal":"A plan.","acceptance_criteria":[{"id":"AC-1","given":"a","when":"b","then":"c"},{"id":"AC-2","given":"d","when":"e","then":"f","source_quote":"x y"}],"non_goals":["code","mocks"],"tasks":[{"id":"T-1","title":"one"}]}`), true, labelsFor(false))
	for _, want := range []string{"*Acceptance criteria*\n• AC-1: given a, when b, then c [Lead's addition]\n• AC-2:", "*Not in scope*\n• code\n• mocks"} {
		if !strings.Contains(spec, want) {
			t.Errorf("spec card lacks %q:\n%s", want, spec)
		}
	}
}
