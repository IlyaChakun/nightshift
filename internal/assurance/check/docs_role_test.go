package check

import (
	"fmt"
	"os"
	"slices"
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
	lines := strings.Split(string(raw), "\n")
	for _, k := range DefaultDocKinds() {
		// Each kind has its own bullet in the "Documents" section; its rules are checked on that line.
		prefix := "- " + strings.ToUpper(k.Name) + " "
		i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
		if i < 0 {
			t.Errorf("roles/lead.md has no line starting %q", prefix)
			continue
		}
		line := lines[i]
		for _, s := range k.Rules.Sections {
			if !strings.Contains(line, "`## "+s+"`") {
				t.Errorf("the %s line does not name the section %q", k.Name, s)
			}
		}
		if k.Rules.Front != strings.Contains(line, "front matter") {
			t.Errorf("the %s line and the rule disagree on front matter (rule: %v)", k.Name, k.Rules.Front)
		}
		if k.Rules.MaxLines > 0 && !strings.Contains(line, fmt.Sprintf("at most %d lines", k.Rules.MaxLines)) {
			t.Errorf("the %s line does not give the limit of %d lines", k.Name, k.Rules.MaxLines)
		}
		if k.Options > 0 && !strings.Contains(line, fmt.Sprintf("at least %s list items", numberWord[k.Options])) {
			t.Errorf("the %s line does not say it weighs at least %d options", k.Name, k.Options)
		}
		if k.Criteria != strings.Contains(line, "Given, When, Then") {
			t.Errorf("the %s line and the rule disagree on Given, When, Then (rule: %v)", k.Name, k.Criteria)
		}
	}
}

var numberWord = map[int]string{1: "one", 2: "two", 3: "three", 4: "four"}
