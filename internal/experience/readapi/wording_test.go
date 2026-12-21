package readapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

func TestTidyDropsWorkerNoiseAndRawPayloads(t *testing.T) {
	for in, want := range map[string]struct {
		text string
		keep bool
	}{
		`worker.turn.started {"job": 3}`:            {"", false},
		`context.earlier {"job": 292, "rules": []}`: {"", false},
		`lead.spec {"goal": "x"}`:                   {"lead spec", true},
		`task_created {"text": "hi"}`:               {"task created: hi", true},
		`lead.question {"text": "Which page?"}`:     {"lead question: Which page?", true},
		`lead.reply {"text": "a\nb \"q\""}`:         {"lead reply: a\nb \"q\"", true},
		"idea -> grilling (lead_started)":           {"idea -> grilling (lead_started)", true},
		"job 7 queued on claude-sub":                {"job 7 queued on claude-sub", true},
		"workers are great":                         {"workers are great", true},
	} {
		got, keep := tidy(in)
		if got != want.text || keep != want.keep {
			t.Errorf("tidy(%q) = %q, %v; want %q, %v", in, got, keep, want.text, want.keep)
		}
	}
}

func TestNoDoorIDs(t *testing.T) {
	if got := noDoorIDs("approved by mcp-remote:U0CLF4YV0VB at 9"); got != "approved by owner (door) at 9" {
		t.Errorf("got %q", got)
	}
	// Review of #693: the bare door names in a card's prose are words, not ids.
	for _, words := range []string{"fix mcp-remote door auth", "the mcp-local-proxy", "mcp-remote: down"} {
		if got := noDoorIDs(words); got != words {
			t.Errorf("noDoorIDs(%q) = %q, want it unchanged", words, got)
		}
	}
}

func TestOutcomeSaysWhyATaskStopped(t *testing.T) {
	mv := func(from, to, ev string) bookdb.BookEvent {
		p, _ := json.Marshal(map[string]string{"from": from, "to": to, "event": ev})
		return bookdb.BookEvent{Kind: "task.moved", Payload: p}
	}
	events := []bookdb.BookEvent{mv("idea", "building", "approve"), mv("building", "escalated", "budget_exhausted")}
	if got := outcomeOf("escalated", "", events); got != "It is escalated after building, cause: budget exhausted." {
		t.Errorf("got %q", got)
	}
	if got := outcomeOf("building", "", events); got != "" {
		t.Errorf("a running task has no outcome, got %q", got)
	}
	if got := outcomeOf("released", "", events); got != "" {
		t.Errorf("a move to another state is not this state's cause, got %q", got)
	}
	if got := outcomeOf("released", "local", events); !strings.Contains(got, "not deployed to local yet") {
		t.Errorf("a released task that waits for a Promote reads as deployed: %q", got)
	}
}
