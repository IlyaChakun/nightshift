// Package journey judges whether a task moved the way its owner expects: it reached a pull
// request in time, it never sat idle on the factory's turn, it did not repeat one failure, every
// owner message got an answer, and the chat thread named the pull request. The checks read a
// task's history only; they decide nothing and move nothing. The pre-upgrade scenario run and
// the replay tests of real defects share them (docs/plan/journeys/README.md).
package journey

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/flow"
)

// Event is one book event of the task. A task.moved event carries From, To and Move.
type Event struct {
	At    time.Time
	Kind  string
	Actor string
	From  string
	To    string
	Move  string
	Text  string // the payload, to tell repeats of the same failure apart
}

// Job is one agent job of the task.
type Job struct {
	ID       int64
	Role     string
	State    string // queued, running, done, failed, canceled
	Created  time.Time
	Finished time.Time // zero while the job is open
}

// Card is one chat message the factory queued in the task's thread.
type Card struct {
	At   time.Time
	Text string
}

// History is what the book holds about one task.
type History struct {
	State  string
	PR     int // the pull request number; 0 before the first push
	Events []Event
	Jobs   []Job
	Cards  []Card
}

// Limits bound how long each step may take before it counts as a defect.
type Limits struct {
	ToPR        time.Duration // from approval to the pull request
	Idle        time.Duration // the factory's turn with no job open and nothing happening
	Answer      time.Duration // from an owner message to the reply in the thread
	BuilderJobs int           // more Builder jobs than this is a loop
	Repeats     int           // the same failure this many times is a loop
}

// DefaultLimits are chosen, not measured: the live runs of 2026-11-29 reached a pull request
// within ~5 minutes of approval, and Lead answered within ~1 minute.
func DefaultLimits() Limits {
	return Limits{ToPR: 45 * time.Minute, Idle: 15 * time.Minute, Answer: 10 * time.Minute, BuilderJobs: 6, Repeats: 3}
}

// Rules, one per kind of defect.
const (
	RuleToPR       = "to_pr"
	RuleStalled    = "stalled"
	RuleLoop       = "loop"
	RuleUnanswered = "unanswered"
	RulePRInThread = "pr_in_thread"
)

// Finding is one defect in a task's history.
type Finding struct {
	Rule   string
	Detail string
}

func (f Finding) String() string { return f.Rule + ": " + f.Detail }

// Check returns the defects of a history at the time now, in rule order. A step whose bound has
// not passed yet is no finding: the caller asks again later.
func Check(h History, now time.Time, l Limits) []Finding {
	var out []Finding
	out = append(out, toPR(h, now, l)...)
	out = append(out, stalled(h, now, l)...)
	out = append(out, loop(h, l)...)
	out = append(out, unanswered(h, now, l)...)
	out = append(out, prInThread(h, now, l)...)
	return out
}

// moveAt is the time of the first move that matches, or zero.
func (h History) moveAt(match func(Event) bool) time.Time {
	for _, e := range h.Events {
		if e.Kind == "task.moved" && match(e) {
			return e.At
		}
	}
	return time.Time{}
}

func (h History) approvedAt() time.Time {
	return h.moveAt(func(e Event) bool { return e.Move == string(flow.Approve) })
}

func (h History) prAt() time.Time {
	return h.moveAt(func(e Event) bool { return e.Move == string(flow.PROpened) })
}

func toPR(h History, now time.Time, l Limits) []Finding {
	approved := h.approvedAt()
	state := flow.State(h.State)
	if approved.IsZero() || state == flow.Canceled || state == flow.Rejected {
		return nil
	}
	opened := h.prAt()
	switch {
	case opened.IsZero() && now.Sub(approved) > l.ToPR:
		return []Finding{{RuleToPR, fmt.Sprintf("no pull request %s after approval; the task is in %s", round(now.Sub(approved)), h.State)}}
	case !opened.IsZero() && opened.Sub(approved) > l.ToPR:
		return []Finding{{RuleToPR, fmt.Sprintf("the pull request came %s after approval", round(opened.Sub(approved)))}}
	}
	return nil
}

// stalled: the factory has the next step, no job is open, and nothing happened for Idle. In
// checks the next step is the code host's CI, which has its own timeout.
func stalled(h History, now time.Time, l Limits) []Finding {
	state := flow.State(h.State)
	if !state.InProgress() || state == flow.Checks {
		return nil
	}
	last := time.Time{}
	for _, e := range h.Events {
		last = later(last, e.At)
	}
	for _, j := range h.Jobs {
		if j.Finished.IsZero() {
			return nil // a running or queued job has its own timeouts
		}
		last = later(last, j.Finished)
	}
	if last.IsZero() || now.Sub(last) <= l.Idle {
		return nil
	}
	return []Finding{{RuleStalled, fmt.Sprintf("in %s with no job open and nothing new for %s", h.State, round(now.Sub(last)))}}
}

// loop: too many Builder jobs, or one failure written again and again.
func loop(h History, l Limits) []Finding {
	var out []Finding
	builders := 0
	for _, j := range h.Jobs {
		if j.Role == "builder" {
			builders++
		}
	}
	if builders > l.BuilderJobs {
		out = append(out, Finding{RuleLoop, fmt.Sprintf("%d Builder jobs, more than %d", builders, l.BuilderJobs)})
	}
	type key struct{ kind, text string }
	seen := map[key]int{}
	var order []key
	for _, e := range h.Events {
		if !failure(e.Kind) {
			continue
		}
		k := key{e.Kind, e.Text}
		if seen[k] == 0 {
			order = append(order, k)
		}
		seen[k]++
	}
	for _, k := range order {
		if seen[k] >= l.Repeats {
			out = append(out, Finding{RuleLoop, fmt.Sprintf("%s written %d times with the same text", k.kind, seen[k])})
		}
	}
	return out
}

// failure lists the event kinds that say a step went wrong; the same one repeating is a loop.
func failure(kind string) bool {
	return slices.Contains([]string{"lead.rejected", "patch.rejected"}, kind) ||
		strings.HasSuffix(kind, ".failed") || strings.HasSuffix(kind, ".error")
}

// unanswered: an owner message with no Lead reply or card after it within Answer.
func unanswered(h History, now time.Time, l Limits) []Finding {
	var out []Finding
	for _, e := range h.Events {
		if e.Kind != "owner_message" || now.Sub(e.At) <= l.Answer {
			continue
		}
		if !h.answered(e.At, e.At.Add(l.Answer)) {
			out = append(out, Finding{RuleUnanswered, fmt.Sprintf("the owner's message of %s got no reply within %s: %s", e.At.UTC().Format("15:04"), round(l.Answer), clip(e.Text))})
		}
	}
	return out
}

func (h History) answered(from, until time.Time) bool {
	for _, e := range h.Events {
		if e.Kind == "lead.reply" && after(e.At, from) && !e.At.After(until) {
			return true
		}
	}
	for _, c := range h.Cards {
		if after(c.At, from) && !c.At.After(until) {
			return true
		}
	}
	return false
}

// prInThread: a task with a chat thread hears about its pull request there.
func prInThread(h History, now time.Time, l Limits) []Finding {
	opened := h.prAt()
	if h.PR == 0 || len(h.Cards) == 0 || opened.IsZero() || now.Sub(opened) <= l.Answer {
		return nil
	}
	names := regexp.MustCompile(`(#|/pull/)` + strconv.Itoa(h.PR) + `\b`)
	for _, c := range h.Cards {
		if !c.At.Before(opened) && names.MatchString(c.Text) {
			return nil
		}
	}
	return []Finding{{RulePRInThread, fmt.Sprintf("the chat thread never named pull request #%d", h.PR)}}
}

func after(t, ref time.Time) bool { return !t.Before(ref) }

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func round(d time.Duration) string { return d.Round(time.Second).String() }

func clip(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "..."
	}
	return s
}
