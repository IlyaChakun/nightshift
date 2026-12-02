package check

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestLeadRoleStatesTheDocRules keeps roles/lead.md in step with DefaultDocKinds: Lead writes the PRD
// and ADRs before doc-lint runs, and its checkout has no templates/, so a rule the role does not state
// costs a turn (a live ADR without front matter went back once, 2026-12-02).
func TestLeadRoleStatesTheDocRules(t *testing.T) {
	raw, err := os.ReadFile("../../../roles/lead.md")
	if err != nil {
		t.Fatal(err)
	}
	role := string(raw)
	for _, k := range DefaultDocKinds() {
		for _, s := range k.Rules.Sections {
			if !strings.Contains(role, "`## "+s+"`") {
				t.Errorf("roles/lead.md does not name the %s section %q", k.Name, s)
			}
		}
		if k.Rules.Front && !strings.Contains(role, "front matter") {
			t.Errorf("roles/lead.md does not say a %s starts with front matter", k.Name)
		}
		if k.Rules.MaxLines > 0 && !strings.Contains(role, fmt.Sprintf("at most %d lines", k.Rules.MaxLines)) {
			t.Errorf("roles/lead.md does not give the %s limit of %d lines", k.Name, k.Rules.MaxLines)
		}
		if k.Options > 0 && !strings.Contains(role, "at least two list items") {
			t.Errorf("roles/lead.md does not say how many options a %s weighs", k.Name)
		}
	}
}
