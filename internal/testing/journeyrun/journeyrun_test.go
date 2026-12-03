package journeyrun_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/journey"
	"github.com/ilyachakun/nightshift/internal/testing/journeyrun"
)

// factory is a fake door and book in one: each poll moves the task one step along a script,
// and it records what the owner did.
type factory struct {
	now    time.Time
	h      journey.History
	card   *doors.Pending
	did    []string
	script func(f *factory) // one factory step per poll
	refuse []error          // errors the next Approve calls return, in order
}

func (f *factory) AddIdea(_ context.Context, _ config.Tenant, _, text, _ string) (bookdb.BookTask, error) {
	f.did = append(f.did, "idea")
	f.h = journey.History{State: "grilling", Events: []journey.Event{{At: f.now, Kind: "task_created", Text: text}}}
	return bookdb.BookTask{ID: 7, Title: text}, nil
}

func (f *factory) Inbox(context.Context, config.Tenant) ([]doors.Pending, error) {
	if f.card == nil {
		return nil, nil
	}
	return []doors.Pending{*f.card}, nil
}

func (f *factory) Reply(_ context.Context, _ config.Tenant, _ int64, text, _ string) error {
	f.did = append(f.did, "reply: "+text)
	f.card = nil
	f.event("owner_message", text)
	return nil
}

func (f *factory) Approve(context.Context, config.Tenant, int64, int, string) error {
	if len(f.refuse) > 0 {
		err := f.refuse[0]
		f.refuse = f.refuse[1:]
		f.did = append(f.did, "approve refused")
		return err
	}
	f.did = append(f.did, "approve")
	f.card = nil
	f.move("queued", "approve")
	return nil
}

func (f *factory) Edit(_ context.Context, _ config.Tenant, _ int64, _ int, note, _ string) error {
	f.did = append(f.did, "edit: "+note)
	f.card = nil
	f.move("grilling", "edit")
	return nil
}

func (f *factory) Cancel(context.Context, config.Tenant, int64, string) error {
	f.did = append(f.did, "cancel")
	f.h.State = "canceled"
	return nil
}

func (f *factory) History(context.Context, int64) (journey.History, error) {
	f.script(f)
	return f.h, nil
}

func (f *factory) event(kind, text string) {
	f.h.Events = append(f.h.Events, journey.Event{At: f.now, Kind: kind, Text: text})
}

func (f *factory) move(to, by string) {
	f.h.Events = append(f.h.Events, journey.Event{At: f.now, Kind: "task.moved", From: f.h.State, To: to, Move: by})
	f.h.State = to
}

func (f *factory) spec() {
	f.event("lead.reply", "Spec: one script.")
	f.move("spec", "docs_drafted")
	f.card = &doors.Pending{TaskID: 7, Version: len(f.h.Events), Kind: chatapi.CardSpec, Buttons: []chatapi.Button{{Action: "approve"}, {Action: "edit"}}}
}

func (f *factory) runner() *journeyrun.Runner {
	return &journeyrun.Runner{
		Door: f, Book: f, Limits: journey.DefaultLimits(), Timeout: time.Hour, Poll: time.Minute,
		Now:   func() time.Time { return f.now },
		Sleep: func(_ context.Context, d time.Duration) error { f.now = f.now.Add(d); return nil },
	}
}

// healthy answers a question, offers a spec after each owner word, builds, names the pull
// request and releases.
func healthy(f *factory) {
	switch {
	case f.h.State == "grilling" && !hasKind(f.h, "lead.reply"):
		f.event("lead.reply", "Which name should it greet?")
		f.card = &doors.Pending{TaskID: 7, Kind: chatapi.CardQuestion}
	case f.h.State == "grilling" && last(f.h) == "owner_message", f.h.State == "grilling" && last(f.h) == "task.moved":
		f.spec()
	case f.h.State == "queued":
		f.move("building", "deps_closed")
	case f.h.State == "building":
		f.h.PR = 12
		f.move("checks", "pr_opened")
		f.h.Cards = append(f.h.Cards, journey.Card{At: f.now, Text: "Pull request #12 is open."})
	case f.h.State == "checks":
		f.event("lead.reply", "The PR link: https://github.com/example-owner/example-solo/pull/12")
		f.move("released", "release_done")
	}
}

func hasKind(h journey.History, kind string) bool {
	for _, e := range h.Events {
		if e.Kind == kind {
			return true
		}
	}
	return false
}

func last(h journey.History) string { return h.Events[len(h.Events)-1].Kind }

func newFactory(script func(*factory)) *factory {
	return &factory{now: time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC), script: script}
}

func TestAHealthyJourneyHasNoFinding(t *testing.T) {
	t.Parallel()
	f := newFactory(healthy)
	res, err := f.runner().Run(t.Context(), "abc1234", journeyrun.Journeys()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].State != "released" || len(res[0].Findings) != 0 {
		t.Fatalf("got %+v", res)
	}
	want := []string{"idea", "reply: " + journeyrun.Answer, "approve"}
	if strings.Join(f.did, "|") != strings.Join(want, "|") {
		t.Fatalf("the owner did %q, want %q", f.did, want)
	}
}

func TestTheAskGoesOutOnceAfterLeadsFirstReply(t *testing.T) {
	t.Parallel()
	f := newFactory(healthy)
	j := journeyrun.Journey{Name: "ask", Idea: func(string) string { return "x" }, Ask: "Will you post the link?"}
	if _, err := f.runner().Run(t.Context(), "t", []journeyrun.Journey{j}); err != nil {
		t.Fatal(err)
	}
	if strings.Count(strings.Join(f.did, "|"), "Will you post the link?") != 1 || f.did[1] != "reply: Will you post the link?" {
		t.Fatalf("the owner did %q", f.did)
	}
}

func TestTheFirstSpecIsEditedThenApproved(t *testing.T) {
	t.Parallel()
	f := newFactory(healthy)
	j := journeyrun.Journey{Name: "edit", Idea: func(string) string { return "x" }, EditNote: "ISO dates"}
	if _, err := f.runner().Run(t.Context(), "t", []journeyrun.Journey{j}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(f.did, "|")
	if !strings.Contains(got, "edit: ISO dates|approve") || strings.Count(got, "edit:") != 1 {
		t.Fatalf("the owner did %q", f.did)
	}
}

func TestAStuckTaskIsReportedAndCanceled(t *testing.T) {
	t.Parallel()
	f := newFactory(func(f *factory) {
		healthy(f)
		if f.h.State == "checks" { // Builder's patch never applied: the task sits in building
			f.h.State, f.h.PR = "building", 0
			f.h.Events = f.h.Events[:len(f.h.Events)-1]
			f.script = func(*factory) {}
		}
	})
	res, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if len(res[0].Findings) == 0 || res[0].Findings[0].Rule != journey.RuleStalled || f.did[len(f.did)-1] != "cancel" {
		t.Fatalf("got %+v, the owner did %q", res, f.did)
	}
}

// Regression (Mac upgrade 2026-12-02, journey spec-edit): the output said only "stopped in
// escalated"; it now quotes the Decision needed card with the reason.
func TestAnEscalatedTaskIsAFindingThatSaysWhy(t *testing.T) {
	t.Parallel()
	f := newFactory(func(f *factory) {
		healthy(f)
		if f.h.State == "building" {
			f.move("escalated", "escalate")
			f.h.Cards = append(f.h.Cards, journey.Card{At: f.now, Text: "Decision needed\nWhy: the preview cannot show\n  any scenario"})
		}
	})
	res, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if len(res[0].Findings) != 1 || res[0].Findings[0].Rule != "state" || f.did[len(f.did)-1] != "cancel" {
		t.Fatalf("got %+v, the owner did %q", res, f.did)
	}
	if d := res[0].Findings[0].Detail; d != "the task stopped in escalated: Decision needed Why: the preview cannot show any scenario" {
		t.Fatalf("detail %q", d)
	}
}

func TestATaskThatNeverRestsTimesOut(t *testing.T) {
	t.Parallel()
	f := newFactory(func(f *factory) {
		if len(f.h.Jobs) == 0 { // Lead runs forever: an open job is never stalled
			f.h.Jobs = []journey.Job{{ID: 1, Role: "lead", State: "running", Created: f.now}}
		}
	})
	res, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if len(res[0].Findings) != 1 || res[0].Findings[0].Rule != "timeout" {
		t.Fatalf("got %+v", res)
	}
}

func TestEveryJourneyNamesItsTag(t *testing.T) {
	t.Parallel()
	for _, j := range journeyrun.Journeys() {
		if idea := j.Idea("abc1234"); !strings.HasPrefix(idea, journeyrun.TitlePrefix+j.Name+" abc1234") {
			t.Errorf("%s: %q must start with its prefix, name and tag, so a later run finds it", j.Name, idea)
		}
	}
}

// Regression (review of #534): a card replaced between the inbox and the click is refused by the
// door; the run reads the inbox again on the next poll instead of giving up the whole run.
func TestARefusedClickIsTriedAgain(t *testing.T) {
	t.Parallel()
	f := newFactory(healthy)
	f.refuse = []error{fmt.Errorf("%w: the card was replaced", doors.ErrDoor)}
	res, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1])
	if err != nil || res[0].State != "released" || len(res[0].Findings) != 0 {
		t.Fatalf("got %+v, %v; the owner did %q", res, err, f.did)
	}
}

// Regression (review of #534): any other error ends the run, and the task is canceled so it
// holds no slot.
func TestAFailedClickCancelsTheTask(t *testing.T) {
	t.Parallel()
	f := newFactory(healthy)
	f.refuse = []error{errors.New("connection reset")}
	if _, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1]); err == nil || f.did[len(f.did)-1] != "cancel" {
		t.Fatalf("err %v; the owner did %q", err, f.did)
	}
}

// Regression (review of #534): when Lead's first reply is already the spec, a message would wait
// for the next Edit, so the question goes back to Lead as the Edit's note.
func TestTheAskIsAnEditOnceTheSpecWaits(t *testing.T) {
	t.Parallel()
	f := newFactory(func(f *factory) {
		if f.h.State == "grilling" && !hasKind(f.h, "lead.reply") {
			f.spec()
			return
		}
		healthy(f)
	})
	j := journeyrun.Journey{Name: "ask", Idea: func(string) string { return "x" }, Ask: "Will you post the link?"}
	res, err := f.runner().Run(t.Context(), "t", []journeyrun.Journey{j})
	if err != nil || res[0].State != "released" {
		t.Fatalf("got %+v, %v", res, err)
	}
	if got := strings.Join(f.did, "|"); got != "idea|edit: Will you post the link?|approve" {
		t.Fatalf("the owner did %q", got)
	}
}

// Regression (review of #534): a task that waits for a person's review is a finding and is
// canceled, like the upgrade's sandbox task, so it holds no slot for the next journey.
func TestATaskInHumanReviewIsAFinding(t *testing.T) {
	t.Parallel()
	f := newFactory(func(f *factory) {
		healthy(f)
		if f.h.State == "checks" {
			f.move("human_review", "accepted")
		}
	})
	res, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1])
	if err != nil || len(res[0].Findings) != 1 || res[0].Findings[0].Rule != "state" || f.did[len(f.did)-1] != "cancel" {
		t.Fatalf("got %+v, %v; the owner did %q", res, err, f.did)
	}
}

// ownerSpec offers each spec with merge: owner, as Lead does for docs-only work (N11), and holds
// such a task for a person's review; unless keep, a spec after the owner's MergeNote says factory.
func ownerSpec(keep bool) func(*factory) {
	return func(f *factory) {
		before := f.h.State
		healthy(f)
		if before != "spec" && f.h.State == "spec" {
			merge := "owner"
			if !keep && slices.Contains(f.did, "edit: "+journeyrun.MergeNote) {
				merge = "factory"
			}
			f.h.Events = append(f.h.Events, journey.Event{At: f.now, Kind: "lead.spec", Merge: merge})
		}
		if f.h.State == "checks" && lastMerge(f.h) == "owner" {
			f.move("human_review", "accepted")
		}
	}
}

func lastMerge(h journey.History) string {
	m := ""
	for _, e := range h.Events {
		if e.Kind == "lead.spec" {
			m = e.Merge
		}
	}
	return m
}

// Regression (Mac upgrade 2026-12-02, journey large-doc): Lead recommends the owner's review for
// docs-only work, the answer "do as you recommend" took it, and the task ended in human_review.
// The run now sends such a spec back once with an explicit merge: factory, then approves.
func TestASpecForTheOwnersReviewIsSentBackOnce(t *testing.T) {
	t.Parallel()
	f := newFactory(ownerSpec(false))
	res, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1])
	if err != nil || res[0].State != "released" || len(res[0].Findings) != 0 {
		t.Fatalf("got %+v, %v; the owner did %q", res, err, f.did)
	}
	want := "idea|reply: " + journeyrun.Answer + "|edit: " + journeyrun.MergeNote + "|approve"
	if got := strings.Join(f.did, "|"); got != want {
		t.Fatalf("the owner did %q, want %q", got, want)
	}
}

// When Lead keeps merge: owner after the owner's explicit choice, the run does not send it back
// again: it approves, and the task waiting for a person stays a finding.
func TestLeadKeepingTheOwnersReviewIsAFinding(t *testing.T) {
	t.Parallel()
	f := newFactory(ownerSpec(true))
	res, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1])
	if err != nil || len(res[0].Findings) != 1 || res[0].Findings[0].Rule != "state" || res[0].State != "human_review" {
		t.Fatalf("got %+v, %v; the owner did %q", res, err, f.did)
	}
	if got := strings.Join(f.did, "|"); strings.Count(got, journeyrun.MergeNote) != 1 || !strings.Contains(got, "approve") {
		t.Fatalf("the owner did %q", got)
	}
}

func TestEveryIdeaAndTheAnswerNameWhoMerges(t *testing.T) {
	t.Parallel()
	for _, s := range []string{journeyrun.Answer, journeyrun.MergeNote} {
		if strings.Contains(s, "as you recommend") || !strings.Contains(strings.ToLower(s), "merge") {
			t.Errorf("%q must choose who merges, not defer to Lead's recommendation", s)
		}
	}
	for _, j := range journeyrun.Journeys() {
		if !strings.Contains(j.Idea("t"), "Merge: factory") {
			t.Errorf("%s: the idea must say the factory merges", j.Name)
		}
	}
}

// Time a job waits for another stack's subscription session extends the deadline (ADR 0036): a
// 90-minute wait moves an hour's timeout to 2.5 hours.
func TestAWaitForTheOtherStacksSessionExtendsTheTimeout(t *testing.T) {
	t.Parallel()
	var begin time.Time
	f := newFactory(func(f *factory) {
		if len(f.h.Jobs) == 0 {
			begin = f.now
			f.h.Jobs = []journey.Job{{ID: 1, Role: "lead", State: "running", Created: f.now}}
			f.h.Events = append(f.h.Events, journey.Event{At: f.now, Kind: journey.LeaseWaiting})
		}
		if f.now.Sub(begin) >= 90*time.Minute && f.h.Events[len(f.h.Events)-1].Kind == journey.LeaseWaiting {
			f.h.Events = append(f.h.Events, journey.Event{At: f.now, Kind: journey.LeaseWaited})
		}
	})
	res, err := f.runner().Run(t.Context(), "t", journeyrun.Journeys()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if len(res[0].Findings) != 1 || res[0].Findings[0].Rule != "timeout" || f.now.Sub(begin) < 150*time.Minute {
		t.Fatalf("got %+v after %s", res, f.now.Sub(begin))
	}
}
