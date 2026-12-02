package leadreply

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/customization/config"
)

// liveReply is one Lead reply of a live task on 2026-12-02 (N17), rebuilt from the task timeline:
// the text, `understood`, draft and options as the owner saw them, the basis split back into items.
type liveReply struct {
	Job   int             `json:"job"`
	Reply json.RawMessage `json:"reply"`
}

func liveReplies(t *testing.T) []liveReply {
	t.Helper()
	raw, err := os.ReadFile("testdata/live-replies-2026-12-02.json")
	if err != nil {
		t.Fatal(err)
	}
	var rs []liveReply
	if err := json.Unmarshal(raw, &rs); err != nil {
		t.Fatal(err)
	}
	return rs
}

// TestLiveRepliesPass: every reply the owner got in the live run passes the chat rules, and so does
// each with one to five words more in `text`, `understood` and the draft: the near misses that cost
// seven of eleven Lead turns of that task (four for 26–27 words of `understood`, one for 65 words).
func TestLiveRepliesPass(t *testing.T) {
	v := config.NewValidator()
	for _, lr := range liveReplies(t) {
		if _, err := Check(v, lr.Reply); err != nil {
			t.Errorf("job %d: %v", lr.Job, err)
		}
		for extra := 1; extra <= 5; extra++ {
			r, err := Check(v, withMoreWords(t, lr.Reply, extra))
			if err != nil {
				t.Errorf("job %d with %d more words: %v", lr.Job, extra, err)
				continue
			}
			if n := Words(r.Understood); n > maxUnderstoodWords {
				t.Errorf("job %d: `understood` kept %d words", lr.Job, n)
			}
		}
	}
}

// withMoreWords adds n words to the text, `understood` and the draft of a reply.
func withMoreWords(t *testing.T, raw json.RawMessage, n int) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"text", "understood", "draft"} {
		if s, ok := m[k].(string); ok {
			m[k] = s + strings.Repeat(" ещё", n)
		}
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWordsSkipBulletsDashesAndArrows(t *testing.T) {
	for s, want := range map[string]int{
		"• one — two → three - four – five": 5,
		"Approve → Builder":                 2,
		"фазы 1–3":                          2,
		"`docs/` и #1030":                   3,
		"  ":                                0,
	} {
		if got := Words(s); got != want {
			t.Errorf("Words(%q) = %d, want %d", s, got, want)
		}
	}
	// 60 words with bullets and dashes are 60 words, not 65.
	text := strings.Repeat("word ", 55) + "• a — b • c — d • e"
	if n := Words(text); n != 60 {
		t.Fatalf("got %d", n)
	}
}

func TestDraftBlankLinesAreLayout(t *testing.T) {
	draft := "Decided: a\n\nDecided: b\n\nProposed: c\n\nProposed: d\n\nOpen: e\n\nOpen: f\n\nOpen: g\n\nOpen: h"
	if n := lines(draft); n != 8 {
		t.Fatalf("got %d lines", n)
	}
}

func TestUnderstoodIsCutAtAWordBoundary(t *testing.T) {
	v := config.NewValidator()
	und := strings.Repeat("слово ", 24) + "конец, и ещё два"
	raw, _ := json.Marshal(map[string]string{"type": "blocker_or_summary", "text": "x", "understood": und})
	r, err := Check(v, raw)
	if err != nil {
		t.Fatal(err)
	}
	if Words(r.Understood) != maxUnderstoodWords || !strings.HasSuffix(r.Understood, "конец…") {
		t.Fatalf("understood = %q", r.Understood)
	}
}

// TestTooLongKeepsTheReply: a reply that is only too long comes back with ErrTooLong and the reply,
// so the conductor can show it after one correction; any other fault comes back without one.
func TestTooLongKeepsTheReply(t *testing.T) {
	v := config.NewValidator()
	r, err := Check(v, []byte(`{"type":"blocker_or_summary","text":"`+strings.Repeat("word ", 80)+`"}`))
	if !errors.Is(err, ErrTooLong) || r.Text == "" {
		t.Fatalf("got %v, %q", err, r.Text)
	}
	_, err = Check(v, []byte(`{"type":"blocker_or_summary","text":"`+strings.Repeat("word ", 80)+`","draft":"`+strings.Repeat("a\\n", 12)+`"}`))
	if err == nil || !strings.Contains(err.Error(), "the text is 80 words") || !strings.Contains(err.Error(), "the draft is 12 lines") {
		t.Fatalf("every overrun in one message: %v", err)
	}
	r, err = Check(v, []byte(`{"type":"decision_needed","understood":"u","text":"`+strings.Repeat("word ", 80)+`"}`))
	if errors.Is(err, ErrTooLong) || err == nil || r.Text != "" {
		t.Fatalf("a broken rule must win over length: %v", err)
	}
}

// TestSchemaMaximumBasisFitsTheCard: the largest basis the schema allows (four checked and three
// inferred items of 80 characters) passes the check and fits one card line with its confidence.
func TestSchemaMaximumBasisFitsTheCard(t *testing.T) {
	v := config.NewValidator()
	item := strings.Repeat("abcd ", 16) // 80 characters
	b := Basis{Checked: []string{item, item, item, item}, Inferred: []string{item, item, item}, Confidence: "high"}
	raw, _ := json.Marshal(map[string]any{"type": "decision_needed", "understood": "u", "text": "Pick.", "options": []map[string]string{{"label": "A"}, {"label": "B"}}, "recommended": 0, "basis": b})
	r, err := Check(v, raw)
	if err != nil {
		t.Fatal(err)
	}
	line := basisLine(FitBasis(r.Basis))
	if n := Words(line); n > maxBasisWords || !strings.HasSuffix(line, "Confidence: high") {
		t.Fatalf("%d words: %q", n, line)
	}
	if got := FitBasis(&Basis{Checked: []string{"a.md"}, Confidence: "high"}); len(got.Checked) != 1 || got.Checked[0] != "a.md" {
		t.Fatalf("a short basis changed: %+v", got)
	}
}

// TestRoleStatesTheLimitsTheCodeUses: the numbers Lead is told are the numbers it is checked by.
func TestRoleStatesTheLimitsTheCodeUses(t *testing.T) {
	role, err := os.ReadFile("../../../roles/lead.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"At most 60 words", "at most 25 words in total", "one line, at most 25 words", "at most 8 short lines and 100 words"} {
		if !strings.Contains(string(role), want) {
			t.Errorf("roles/lead.md does not say %q", want)
		}
	}
	if maxReplyWords != 60 || maxBasisWords != 25 || maxUnderstoodWords != 25 || maxDraftLines != 8 || maxDraftWords != 100 {
		t.Error("a limit changed: update roles/lead.md and this test")
	}
}
