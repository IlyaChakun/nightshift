package dispatch

import (
	"reflect"
	"testing"
)

const planDoc = `# Phase 0

Intro text that is no card.

## 0.1.1 Store the reports

Goal: the reports survive a restart.
Acceptance criteria:
- a stored report is listed after a restart
- a report over 10 MB is refused
  with a clear message
Out of scope: export.
Check: ` + "`make test`" + ` and one restart on the preview.

## 0.1.2. Export as CSV

**Цель:** отчёт выгружается в CSV.

### Критерии
- CSV opens in a spreadsheet

### Вне задачи
- Excel

**Проверка**: ` + "`make e2e`" + `

## Notes

Goal: not a card, the heading has no id.
`

func TestParseCards(t *testing.T) {
	ru := map[string][]string{labelGoal: {"Цель"}, labelCriteria: {"Критерии"}, labelOutOfScope: {"Вне задачи"}, labelCheck: {"Проверка"}}
	got := parseCards(planDoc, "docs/plan/phase-0.md", ru)
	want := []planCard{
		{
			Path: "docs/plan/phase-0.md", ID: "0.1.1", Title: "Store the reports",
			Goal:       "the reports survive a restart.",
			Criteria:   []string{"a stored report is listed after a restart", "a report over 10 MB is refused with a clear message"},
			OutOfScope: []string{"export."}, Check: "`make test` and one restart on the preview.",
		},
		{
			Path: "docs/plan/phase-0.md", ID: "0.1.2", Title: "Export as CSV",
			Goal: "отчёт выгружается в CSV.", Criteria: []string{"CSV opens in a spreadsheet"},
			OutOfScope: []string{"Excel"}, Check: "`make e2e`",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cards\n%#v\nwant\n%#v", got, want)
	}
	for _, c := range got {
		if p := c.problems(); len(p) != 0 {
			t.Fatalf("card %s: %v", c.ID, p)
		}
	}
}

func TestACardWithoutFieldsFailsTheCheck(t *testing.T) {
	cards := parseCards("## K2 Card mode\n\nGoal: one Lead job.\n", "plan.md", nil)
	if len(cards) != 1 {
		t.Fatalf("cards %+v", cards)
	}
	want := []string{"an acceptance criterion", "what is out of scope", "how to check it"}
	if got := cards[0].problems(); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems %v", got)
	}
}

func TestASubheadingStaysInsideItsCard(t *testing.T) {
	cards := parseCards("## A1 One\n### Goal\nfirst\n## A2 Two\nGoal: second\n", "p.md", nil)
	if len(cards) != 2 || cards[0].Goal != "first" || cards[1].Goal != "second" {
		t.Fatalf("cards %+v", cards)
	}
}

func TestCardRefs(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []cardRef
	}{
		{"Сделай #0.1.1", []cardRef{{"", "0.1.1"}}},
		{"do docs/plan/phase-0.md#0.1.2 then #0.1.1 and #0.1.2", []cardRef{{"docs/plan/phase-0.md", "0.1.2"}, {"", "0.1.1"}, {"", "0.1.2"}}},
		{"see (#K2).", []cardRef{{"", "K2"}}},
		{"post in #general, issue#12 is not a card, nor is #readme", nil},
	} {
		if got := cardRefs(tc.text); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestFindCard(t *testing.T) {
	cards := []planCard{{Path: "a.md", ID: "1"}, {Path: "b.md", ID: "1"}, {Path: "b.md", ID: "2"}}
	if c, ok := findCard(cardRef{ID: "2"}, cards); !ok || c.Path != "b.md" {
		t.Fatalf("unique id: %+v %v", c, ok)
	}
	if _, ok := findCard(cardRef{ID: "1"}, cards); ok {
		t.Fatal("an id in two files is ambiguous")
	}
	if c, ok := findCard(cardRef{Path: "a.md", ID: "1"}, cards); !ok || c.Path != "a.md" {
		t.Fatalf("path and id: %+v %v", c, ok)
	}
}

func FuzzParseCards(f *testing.F) {
	f.Add(planDoc)
	f.Add("## 1\n- **Goal**:\n#\n")
	f.Fuzz(func(t *testing.T, doc string) {
		for _, c := range parseCards(doc, "p.md", nil) {
			if c.ID == "" {
				t.Fatal("a card without an id")
			}
		}
		_ = cardRefs(doc)
	})
}
