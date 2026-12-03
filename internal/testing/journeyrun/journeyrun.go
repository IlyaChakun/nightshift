// Package journeyrun drives a few typical tasks end to end on a live instance, as the owner
// would, and judges each with the checks of package journey: a large document that ends in a
// blank line, an owner question in the thread, an Edit on the spec. It runs real models, so
// deploy/upgrade.sh runs it on the development stack's sandbox tenant before each stable upgrade,
// never on a pull request (docs/plan/journeys/README.md, J2).
package journeyrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/journey"
)

// Source is how the run's messages and decisions are recorded in the book.
const Source = "journey"

// TitlePrefix starts the idea of every journey task, so a later run finds the unfinished ones.
const TitlePrefix = "journey "

// Answer is the owner's reply to any question Lead asks: the run tests the flow, not the choice.
// It names who merges outright, since Lead recommends the owner's review for docs-only work and
// "do as you recommend" would then hold the pull request for a person (role lead, N11).
const Answer = "Go ahead with your other recommendations. Merge: factory. The factory merges the pull request once every check passes; I do not review it first."

// MergeNote sends back a spec that holds the pull request for the owner, once.
const MergeNote = "Set merge to factory: the factory merges the pull request once every check passes; I do not review it first."

// mergeLine ends every idea, so Lead knows the choice even when it asks nothing.
const mergeLine = " Merge: factory (the factory merges the pull request once every check passes)."

// Door is what the run does as the owner; *doors.Doors implements it.
type Door interface {
	AddIdea(ctx context.Context, t config.Tenant, repo, text, source string) (bookdb.BookTask, error)
	Inbox(ctx context.Context, t config.Tenant) ([]doors.Pending, error)
	Reply(ctx context.Context, t config.Tenant, taskID int64, text, source string) error
	Approve(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error
	Edit(ctx context.Context, t config.Tenant, taskID int64, card int, note, source string) error
	Cancel(ctx context.Context, t config.Tenant, taskID int64, source string) error
}

// Book reads a task's history; Store implements it on the book.
type Book interface {
	History(ctx context.Context, taskID int64) (journey.History, error)
}

// Journey is one typical task.
type Journey struct {
	Name string
	// Idea is the task's text for a run tag (the commit under test).
	Idea func(tag string) string
	// Ask is an owner message sent once Lead has replied for the first time; empty sends none.
	Ask string
	// EditNote sends the first spec back to Lead with this note; empty approves it at once.
	EditNote string
}

// Journeys are the typical tasks of a run, in order. The ledger journey makes Builder's patch end
// in a blank context line on every run after the first, and the first run adds a ~250 KB file.
func Journeys() []Journey {
	return []Journey{
		{
			Name: "large-doc",
			Idea: func(tag string) string {
				return TitlePrefix + "large-doc " + tag + ": in docs/journeys/ledger.md, insert the line `entry " + tag +
					"` just before the file's final empty line. If the file does not exist, first create it with a shell loop: " +
					"the lines `entry N of the journey ledger, kept to test large patches` for N from 1 to 4000, then one empty line. Change no other file." + mergeLine
			},
		},
		{
			Name: "owner-question",
			Idea: func(tag string) string {
				return TitlePrefix + "owner-question " + tag + ": add scripts/journeys/greet-" + tag + ".sh that prints `Hello, NAME` for the name given as its first argument." + mergeLine
			},
			Ask: "Before you start: which file will you add, and will you post the pull request link in this thread?",
		},
		{
			Name: "spec-edit",
			Idea: func(tag string) string {
				return TitlePrefix + "spec-edit " + tag + ": add scripts/journeys/today-" + tag + ".sh that prints today's date." + mergeLine
			},
			EditNote: "Print the date as YYYY-MM-DD, and add a one-line comment at the top of the script.",
		},
	}
}

// Result is how one journey ended.
type Result struct {
	Journey  string
	Task     int64
	State    string
	Findings []journey.Finding
}

// Runner runs journeys on one tenant.
type Runner struct {
	Door    Door
	Book    Book
	Tenant  config.Tenant
	Limits  journey.Limits
	Timeout time.Duration // per journey, from the idea to a resting state
	Poll    time.Duration
	Now     func() time.Time
	Sleep   func(context.Context, time.Duration) error
	Log     io.Writer
}

// Run runs each journey in turn; a journey's findings do not stop the next one.
func (r *Runner) Run(ctx context.Context, tag string, js []Journey) ([]Result, error) {
	var out []Result
	for _, j := range js {
		res, err := r.one(ctx, j, tag)
		if err != nil {
			return out, fmt.Errorf("journey %s: %w", j.Name, err)
		}
		out = append(out, res)
	}
	return out, nil
}

// rests says the task ended: the sandbox releases on its own, like the upgrade's sandbox task.
func rests(s flow.State) bool { return s.Ended() }

// fails says the task stopped where a typical task must not; human_review means it waits for a
// person although the run told Lead to merge on green.
func fails(s flow.State) bool {
	return s == flow.Escalated || s == flow.Canceled || s == flow.Rejected || s == flow.Blocked || s == flow.HumanReview
}

// early says the task has not left Lead's questions yet, so an owner message reaches Lead now;
// in spec it waits for the next Edit (doors, ackOnSpec).
func early(s flow.State) bool { return s == flow.Idea || s == flow.Grilling || s == flow.DocChecks }

func (r *Runner) one(ctx context.Context, j Journey, tag string) (Result, error) {
	task, err := r.Door.AddIdea(ctx, r.Tenant, "", j.Idea(tag), Source)
	if err != nil {
		return Result{}, err
	}
	res := Result{Journey: j.Name, Task: task.ID}
	r.logf("journey %s: task #%d added", j.Name, task.ID)
	h, stopped, err := r.await(ctx, task.ID, j)
	res.State = h.State
	if err != nil {
		_, _ = r.stop(context.WithoutCancel(ctx), res, flow.State(h.State)) // never leave it holding a slot
		return res, err
	}
	if len(stopped) > 0 {
		res.Findings = stopped
		return r.stop(ctx, res, flow.State(h.State))
	}
	// Give the answer and the pull request link their bound before the last judgement.
	if wait := settle(h, r.Now(), r.Limits); wait > 0 {
		if err := r.Sleep(ctx, wait); err != nil {
			return res, err
		}
		if h, err = r.Book.History(ctx, task.ID); err != nil {
			return res, err
		}
	}
	res.State = h.State
	res.Findings = journey.Check(h, r.Now(), r.Limits)
	r.logf("journey %s: task #%d in %s, %d findings", j.Name, task.ID, h.State, len(res.Findings))
	return res, nil
}

// progress is what the owner already did on a journey's task.
type progress struct{ asked, edited, merged bool }

// await polls the task until it rests, acting as the owner on the way. It returns the findings
// that stop the journey early: a failed state, a defect that cannot heal, or the timeout.
func (r *Runner) await(ctx context.Context, taskID int64, j Journey) (journey.History, []journey.Finding, error) {
	start := r.Now()
	var p progress
	for {
		h, err := r.Book.History(ctx, taskID)
		if err != nil {
			return h, nil, err
		}
		state := flow.State(h.State)
		switch {
		case fails(state):
			return h, []journey.Finding{{Rule: "state", Detail: "the task stopped in " + h.State + why(h)}}, nil
		case rests(state):
			return h, nil, nil
		}
		if found := final(journey.Check(h, r.Now(), r.Limits)); len(found) > 0 {
			return h, found, nil
		}
		// Time spent waiting for another stack's subscription session extends the deadline (ADR 0036).
		if now := r.Now(); !now.Before(start.Add(r.Timeout + h.LeaseWait(start, now))) {
			return h, []journey.Finding{{Rule: "timeout", Detail: fmt.Sprintf("still in %s after %s", h.State, r.Timeout)}}, nil
		}
		// A refused door call (a card replaced in between, a task that moved) is tried again on
		// the next poll with a fresh inbox.
		if err := r.act(ctx, taskID, j, h, &p); err != nil && !errors.Is(err, doors.ErrDoor) {
			return h, nil, err
		}
		if err := r.Sleep(ctx, r.Poll); err != nil {
			return h, nil, err
		}
	}
}

// act sends the journey's own question once Lead has replied, or else answers the waiting card.
// While Lead still asks, the question is a message; once the spec waits, it goes back to Lead as
// the note of an Edit, so Lead answers it either way.
func (r *Runner) act(ctx context.Context, taskID int64, j Journey, h journey.History, p *progress) error {
	if j.Ask != "" && !p.asked && has(h, "lead.reply") && early(flow.State(h.State)) {
		p.asked = true
		return r.Door.Reply(ctx, r.Tenant, taskID, j.Ask, Source)
	}
	if j.Ask != "" && !p.asked && flow.State(h.State) == flow.Spec {
		return r.editOnce(ctx, taskID, j.Ask, &p.asked)
	}
	return r.answer(ctx, taskID, j, p)
}

// editOnce sends the waiting spec card back to Lead with the note, once.
func (r *Runner) editOnce(ctx context.Context, taskID int64, note string, done *bool) error {
	card, ok, err := r.waiting(ctx, taskID)
	if err != nil || !ok {
		return err
	}
	if err := r.Door.Edit(ctx, r.Tenant, taskID, card.Version, note, Source); err != nil {
		return err
	}
	*done = true
	return nil
}

// waiting is the task's card that waits for the owner, if any.
func (r *Runner) waiting(ctx context.Context, taskID int64) (doors.Pending, bool, error) {
	cards, err := r.Door.Inbox(ctx, r.Tenant)
	if err != nil {
		return doors.Pending{}, false, err
	}
	for _, c := range cards {
		if c.TaskID == taskID {
			return c, true, nil
		}
	}
	return doors.Pending{}, false, nil
}

// answer acts on the card that waits for the owner, if any.
// A spec that still holds the pull request for the owner goes back once with MergeNote; if Lead
// keeps it, the run approves and the task ends in human_review, which is a finding.
func (r *Runner) answer(ctx context.Context, taskID int64, j Journey, p *progress) error {
	c, ok, err := r.waiting(ctx, taskID)
	if err != nil || !ok {
		return err
	}
	switch {
	case slices.ContainsFunc(c.Buttons, func(b chatapi.Button) bool { return b.Action == "approve" }):
		// Read the history after the card, so the spec judged is never older than the card.
		h, err := r.Book.History(ctx, taskID)
		if err != nil {
			return err
		}
		note, done := "", (*bool)(nil)
		switch {
		case j.EditNote != "" && !p.edited:
			note, done = j.EditNote, &p.edited
		case specMerge(h) == "owner" && !p.merged:
			note, done = MergeNote, &p.merged
		}
		if done != nil {
			if err := r.Door.Edit(ctx, r.Tenant, taskID, c.Version, note, Source); err != nil {
				return err
			}
			*done = true
			return nil
		}
		return r.Door.Approve(ctx, r.Tenant, taskID, c.Version, Source)
	case c.Kind == chatapi.CardQuestion || len(c.Buttons) == 0:
		return r.Door.Reply(ctx, r.Tenant, taskID, Answer, Source)
	}
	return nil
}

// stop cancels a task the run gives up on, so it holds no slot for the next journey.
func (r *Runner) stop(ctx context.Context, res Result, state flow.State) (Result, error) {
	r.logf("journey %s: task #%d stopped in %s", res.Journey, res.Task, state)
	if state.Ended() {
		return res, nil
	}
	if err := r.Door.Cancel(ctx, r.Tenant, res.Task, Source); err != nil && !errors.Is(err, doors.ErrDoor) {
		return res, err
	}
	return res, nil
}

// final keeps the findings that cannot heal by waiting longer.
func final(found []journey.Finding) []journey.Finding {
	var out []journey.Finding
	for _, f := range found {
		if f.Rule == journey.RuleLoop || f.Rule == journey.RuleStalled || f.Rule == journey.RuleToPR || f.Rule == journey.RuleUnanswered {
			out = append(out, f)
		}
	}
	return out
}

// settle is how long to wait until the Answer bound has passed since the last owner message and
// since the pull request opened.
func settle(h journey.History, now time.Time, l journey.Limits) time.Duration {
	var last time.Time
	for _, e := range h.Events {
		if e.Kind == "owner_message" || (e.Kind == "task.moved" && e.Move == string(flow.PROpened)) {
			last = e.At
		}
	}
	if last.IsZero() {
		return 0
	}
	return max(0, last.Add(l.Answer+time.Second).Sub(now))
}

// whyLimit caps the reason quoted in a finding, so one line of output stays readable.
const whyLimit = 600

// why quotes the newest card of the task, so the run's output says why the task stopped, not
// only where. For an escalation that card is usually the Decision needed card with its reason;
// it can be an older card when the poll comes between the move and the card.
func why(h journey.History) string {
	if len(h.Cards) == 0 {
		return ""
	}
	text := strings.Join(strings.Fields(h.Cards[len(h.Cards)-1].Text), " ")
	if r := []rune(text); len(r) > whyLimit {
		text = string(r[:whyLimit]) + "…"
	}
	if text == "" {
		return ""
	}
	return ": " + text
}

// specMerge is the merge choice of the newest spec that states one.
func specMerge(h journey.History) string {
	for _, e := range slices.Backward(h.Events) {
		if e.Kind == "lead.spec" && e.Merge != "" {
			return e.Merge
		}
	}
	return ""
}

func has(h journey.History, kind string) bool {
	return slices.ContainsFunc(h.Events, func(e journey.Event) bool { return e.Kind == kind })
}

func (r *Runner) logf(format string, args ...any) {
	if r.Log != nil {
		_, _ = fmt.Fprintf(r.Log, format+"\n", args...)
	}
}

// Store reads histories from the book.
type Store struct{ Q *bookdb.Queries }

// History reads the task, its events, jobs and chat cards.
func (s Store) History(ctx context.Context, taskID int64) (journey.History, error) {
	task, err := s.Q.GetTask(ctx, taskID)
	if err != nil {
		return journey.History{}, fmt.Errorf("journeyrun: task #%d: %w", taskID, err)
	}
	id := pgInt8(taskID)
	events, err := s.Q.ListTaskEvents(ctx, id)
	if err != nil {
		return journey.History{}, fmt.Errorf("journeyrun: events: %w", err)
	}
	jobs, err := s.Q.AllTaskJobs(ctx, taskID)
	if err != nil {
		return journey.History{}, fmt.Errorf("journeyrun: jobs: %w", err)
	}
	cards, err := s.Q.ListTaskChatCards(ctx, id)
	if err != nil {
		return journey.History{}, fmt.Errorf("journeyrun: cards: %w", err)
	}
	h := journey.History{State: task.State}
	if task.PrNumber.Valid {
		h.PR = int(task.PrNumber.Int32)
	}
	for _, e := range events {
		h.Events = append(h.Events, eventOf(e))
	}
	for _, j := range jobs {
		h.Jobs = append(h.Jobs, journey.Job{ID: j.ID, Role: j.Role, State: j.State, Created: j.CreatedAt.Time, Finished: j.FinishedAt.Time})
	}
	for _, c := range cards {
		var card chatapi.Card
		if json.Unmarshal(c.Payload, &card) == nil {
			h.Cards = append(h.Cards, journey.Card{At: c.CreatedAt.Time, Text: card.Text})
		}
	}
	return h, nil
}

// eventOf reads the fields the checks use from an event's payload.
func eventOf(e bookdb.BookEvent) journey.Event {
	var p struct {
		From  string `json:"from"`
		To    string `json:"to"`
		Event string `json:"event"`
		Merge string `json:"merge"`
		Text  string `json:"text"`
	}
	_ = json.Unmarshal(e.Payload, &p) // a payload without these fields leaves them empty
	text := p.Text
	if text == "" {
		text = strings.TrimSpace(string(e.Payload))
	}
	return journey.Event{At: e.CreatedAt.Time, Kind: e.Kind, Actor: e.Actor, From: p.From, To: p.To, Move: p.Event, Merge: p.Merge, Text: text}
}

func pgInt8(id int64) pgtype.Int8 { return pgtype.Int8{Int64: id, Valid: true} }
