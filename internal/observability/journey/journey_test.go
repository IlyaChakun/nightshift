package journey_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/ilyachakun/nightshift/internal/observability/journey"
)

const journeyDir = "../../../testdata/journeys"

// replay is a history in testdata/journeys: times are minutes after a fixed start.
type replay struct {
	Now    float64
	State  string
	PR     int
	Events []struct {
		At                         float64
		Kind, From, To, Move, Text string
	}
	Jobs []struct {
		ID                int64
		Role, State       string
		Created, Finished float64
	}
	Cards []struct {
		At   float64
		Text string
	}
	Want []string
}

var start = time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)

func at(minutes float64) time.Time { return start.Add(time.Duration(minutes * float64(time.Minute))) }

func (r replay) history() journey.History {
	h := journey.History{State: r.State, PR: r.PR}
	for _, e := range r.Events {
		h.Events = append(h.Events, journey.Event{At: at(e.At), Kind: e.Kind, From: e.From, To: e.To, Move: e.Move, Text: e.Text})
	}
	for _, j := range r.Jobs {
		job := journey.Job{ID: j.ID, Role: j.Role, State: j.State, Created: at(j.Created)}
		if j.Finished > 0 {
			job.Finished = at(j.Finished)
		}
		h.Jobs = append(h.Jobs, job)
	}
	for _, c := range r.Cards {
		h.Cards = append(h.Cards, journey.Card{At: at(c.At), Text: c.Text})
	}
	return h
}

// TestReplays checks every history in testdata/journeys: each real defect of a live run becomes
// one there, with the findings it must raise.
func TestReplays(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join(journeyDir, "*.yaml"))
	if err != nil || len(files) < 5 {
		t.Fatalf("replays: %v %v", files, err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".yaml"), func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(file) //nolint:gosec // G304: a path from a glob of the replay directory
			if err != nil {
				t.Fatal(err)
			}
			var r replay
			if err := yaml.Unmarshal(raw, &r); err != nil {
				t.Fatal(err)
			}
			found := journey.Check(r.history(), at(r.Now), journey.DefaultLimits())
			var rules []string
			for _, f := range found {
				rules = append(rules, f.Rule)
			}
			if !slices.Equal(rules, r.Want) && (len(rules) > 0 || len(r.Want) > 0) {
				t.Errorf("findings %v, want %v:\n%v", rules, r.Want, found)
			}
		})
	}
}

func TestAPullRequestNumberIsMatchedWhole(t *testing.T) {
	t.Parallel()
	h := journey.History{State: "human_review", PR: 3,
		Events: []journey.Event{{At: at(0), Kind: "task.moved", Move: "pr_opened"}},
		Cards:  []journey.Card{{At: at(1), Text: "pull request #30 is open"}}}
	found := journey.Check(h, at(30), journey.DefaultLimits())
	if len(found) != 1 || found[0].Rule != journey.RulePRInThread {
		t.Fatalf("#30 must not count as #3: %v", found)
	}
	h.Cards = append(h.Cards, journey.Card{At: at(2), Text: "Saved on task #3"})
	if found := journey.Check(h, at(30), journey.DefaultLimits()); len(found) != 1 {
		t.Fatalf("the task's own number is not the pull request: %v", found)
	}
	h.Cards = append(h.Cards, journey.Card{At: at(2), Text: "https://github.com/example-owner/example-solo/pull/3"})
	if found := journey.Check(h, at(30), journey.DefaultLimits()); len(found) != 0 {
		t.Fatalf("a link to the pull request names it: %v", found)
	}
}

func TestACanceledTaskOwesNoPullRequest(t *testing.T) {
	t.Parallel()
	h := journey.History{State: "canceled",
		Events: []journey.Event{{At: at(0), Kind: "task.moved", Move: "approve"}}}
	if found := journey.Check(h, at(120), journey.DefaultLimits()); len(found) != 0 {
		t.Fatalf("a canceled task is not late: %v", found)
	}
}

func TestALatePullRequestIsAFindingEvenOnceOpened(t *testing.T) {
	t.Parallel()
	h := journey.History{State: "released",
		Events: []journey.Event{
			{At: at(0), Kind: "task.moved", Move: "approve"},
			{At: at(50), Kind: "task.moved", Move: "pr_opened"},
		}}
	found := journey.Check(h, at(60), journey.DefaultLimits())
	if len(found) != 1 || found[0].Rule != journey.RuleToPR || !strings.Contains(found[0].Detail, "50m0s") {
		t.Fatalf("got %v", found)
	}
}

func TestAnOwnerTurnIsNeverStalled(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"spec", "human_review", "escalated", "released"} {
		h := journey.History{State: state, Events: []journey.Event{{At: at(0), Kind: "task.moved"}}}
		if found := journey.Check(h, at(600), journey.DefaultLimits()); len(found) != 0 {
			t.Errorf("%s waits for a person, not the factory: %v", state, found)
		}
	}
}

func TestTheClockStartsAtTheLatestApproval(t *testing.T) {
	t.Parallel()
	h := journey.History{State: "checks",
		Events: []journey.Event{
			{At: at(0), Kind: "task.moved", Move: "approve"},
			{At: at(1), Kind: "task.moved", Move: "research_needed"},
			{At: at(60), Kind: "task.moved", Move: "approve"},
			{At: at(70), Kind: "task.moved", Move: "pr_opened"},
		}}
	if found := journey.Check(h, at(75), journey.DefaultLimits()); len(found) != 0 {
		t.Fatalf("the owner's time before the second approval is not the factory's: %v", found)
	}
}

func TestWaitingForOthersIsNotStalled(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"grilling", "queued", "merging", "checks"} {
		h := journey.History{State: state,
			Events: []journey.Event{{At: at(0), Kind: "lead.reply", Text: "Which name should it greet?"}},
			Jobs:   []journey.Job{{ID: 1, Role: "lead", State: "done", Created: at(-1), Finished: at(0)}}}
		if found := journey.Check(h, at(120), journey.DefaultLimits()); len(found) != 0 {
			t.Errorf("%s waits for the owner, other tasks or CI: %v", state, found)
		}
	}
}

// The thread note the conductor posts after the first push (dispatch prnotes.go) names the PR.
func TestTheConductorsPRNoteSatisfiesTheThreadCheck(t *testing.T) {
	t.Parallel()
	h := journey.History{State: "human_review", PR: 12,
		Events: []journey.Event{{At: at(0), Kind: "task.moved", Move: "pr_opened"}},
		Cards:  []journey.Card{{At: at(0.5), Text: "Builder opened pull request #12: https://github.com/example-owner/example-solo/pull/12. I write here when it is merged."}}}
	if found := journey.Check(h, at(30), journey.DefaultLimits()); len(found) != 0 {
		t.Fatalf("got %v", found)
	}
}

// Time a job waited for another stack's subscription session does not count against the task
// (ADR 0036): the same late pull request is fine after a 10-minute wait, an answer late only
// because of a wait is in time, and a wait still open counts too (review of B3).
func TestWaitsForTheOtherStacksSessionAreAllowedFor(t *testing.T) {
	t.Parallel()
	h := journey.History{State: "released",
		Events: []journey.Event{
			{At: at(0), Kind: "task.moved", Move: "approve"},
			{At: at(10), Kind: journey.LeaseWaiting},
			{At: at(20), Kind: journey.LeaseWaited},
			{At: at(50), Kind: "task.moved", Move: "pr_opened"},
			{At: at(51), Kind: "owner_message", Text: "why?"},
			{At: at(52), Kind: journey.LeaseWaiting},
			{At: at(60), Kind: journey.LeaseWaited},
			{At: at(64), Kind: "lead.reply"},
		}}
	if found := journey.Check(h, at(70), journey.DefaultLimits()); len(found) != 0 {
		t.Fatalf("got %v", found)
	}
	h.Events[2].At = at(11) // a short wait does not cover a late pull request
	if found := journey.Check(h, at(70), journey.DefaultLimits()); len(found) != 1 || found[0].Rule != journey.RuleToPR {
		t.Fatalf("got %v", found)
	}
}

// A wait that is still open counts up to now, so a job queued behind another stack's long job is
// not a missing pull request yet.
func TestAnOpenWaitCountsUpToNow(t *testing.T) {
	t.Parallel()
	h := journey.History{State: "building",
		Jobs: []journey.Job{{ID: 1, Role: "builder", State: "running", Created: at(20)}},
		Events: []journey.Event{
			{At: at(0), Kind: "task.moved", Move: "approve"},
			{At: at(20), Kind: journey.LeaseWaiting},
		}}
	if found := journey.Check(h, at(60), journey.DefaultLimits()); len(found) != 0 {
		t.Fatalf("got %v", found)
	}
	if got := h.LeaseWait(at(30), at(60)); got != 30*time.Minute {
		t.Fatalf("wait clipped to the span: %v", got)
	}
}

// A wait whose end was never written (the worker died while waiting) closes when a job of the task
// starts its turn, so it does not extend the bounds forever (review of B3).
func TestAWaitWithoutItsEndClosesAtTheNextTurn(t *testing.T) {
	t.Parallel()
	h := journey.History{State: "building",
		Events: []journey.Event{
			{At: at(0), Kind: "task.moved", Move: "approve"},
			{At: at(5), Kind: journey.LeaseWaiting},
			{At: at(10), Kind: "worker.turn.started"},
		}}
	if got := h.LeaseWait(at(0), at(120)); got != 5*time.Minute {
		t.Fatalf("wait %v, want 5m", got)
	}
	if found := journey.Check(h, at(120), journey.DefaultLimits()); len(found) == 0 || found[0].Rule != journey.RuleToPR {
		t.Fatalf("got %v", found)
	}
}
