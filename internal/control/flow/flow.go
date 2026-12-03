// Package flow is the task state machine of design section 7. It is pure: it decides the
// next state, and the book applies it with a compare-and-set on (state, version, head_sha).
package flow

import (
	"errors"
	"fmt"
	"slices"
)

// State of a task. The values are stored in book.tasks.state.
type State string

// States from the diagram in design section 7.
const (
	Idea         State = "idea"
	Grilling     State = "grilling"
	DocChecks    State = "doc_checks"
	Spec         State = "spec"
	DesignReview State = "design_review"
	Queued       State = "queued"
	Blocked      State = "blocked"
	Building     State = "building"
	Checks       State = "checks"
	Review       State = "review"
	Preview      State = "preview"
	Acceptance   State = "acceptance"
	HumanReview  State = "human_review"
	Ready        State = "ready"
	Merging      State = "merging"
	Released     State = "released"
	RolledBack   State = "rolled_back"
	HandedOff    State = "handed_off"
	MergedByTeam State = "merged_by_team"
	Escalated    State = "escalated"
	Rejected     State = "rejected"
	Canceled     State = "canceled"
)

// Event moves a task. Decisions from people and results from roles both arrive as events.
type Event string

// Events of design section 7.
const (
	LeadStarted    Event = "lead_started"
	DocsDrafted    Event = "docs_drafted"
	DocFindings    Event = "doc_findings"
	DocLoopPassed  Event = "doc_loop_passed"
	Edit           Event = "edit"
	AskReview      Event = "review"
	Approve        Event = "approve"
	Reject         Event = "reject"
	Comments       Event = "comments"
	DepsClosed     Event = "deps_closed"
	DepCanceled    Event = "dep_canceled"
	BlockDecided   Event = "block_decided"
	PROpened       Event = "pr_opened"
	Findings       Event = "findings"
	AllGreen       Event = "all_green"
	Returned       Event = "returned"
	VerifierOK     Event = "verifier_ok"
	EnvUp          Event = "env_up"
	EnvFailedCode  Event = "env_failed_code"
	InfraFailed    Event = "infra_failed"
	ScenarioFailed Event = "scenario_failed"
	Accepted       Event = "accepted"
	ReviewRequired Event = "review_required"
	RequestChanges Event = "request_changes"
	Merge          Event = "merge"
	HandOff        Event = "hand_off"
	TeamMerged     Event = "team_merged"
	PRClosed       Event = "pr_closed"
	// VerifierUnavailable keeps the review distinct from a pass in the task history.
	VerifierUnavailable Event = "verifier_unavailable"
	// MergedOutside and ClosedOutside: someone merged or closed the pull request on the code
	// host while the task waited for a person, so the task follows what happened there.
	MergedOutside Event = "merged_outside"
	ClosedOutside Event = "closed_outside"
	TrainConflict Event = "train_conflict"
	ReleaseDone   Event = "release_done"
	Rollback      Event = "rollback"
	// ReleaseFailed: the merge was released, its smoke failed and the previous revision is live
	// again; the task goes straight to rolled_back.
	ReleaseFailed   Event = "release_failed"
	RevertMerged    Event = "revert_merged"
	BudgetExhausted Event = "budget_exhausted"
	// JobFailed: a role's job ended without a result (an error, a timeout, a stopped worker);
	// like BudgetExhausted it escalates from any working state, under its own name.
	JobFailed Event = "job_failed"
	// Escalate: a role asked for a person (a Verifier escalation, Builder blocked) or its result
	// could not be read; like BudgetExhausted it escalates from any working state, under its own
	// name, so the owner does not read it as a spent budget.
	Escalate Event = "escalate"
	Continue Event = "continue"
	Revisit  Event = "revisit"
	// ResearchNeeded: Builder stopped because the plan needs a choice the spec does not cover;
	// the task goes back to Lead (design section 6, "Research before building").
	ResearchNeeded Event = "research_needed"
	Cancel         Event = "cancel"
)

// Profile is the tenant's governance: solo merges itself, team hands the PR to people.
type Profile string

// Profiles from schemas/tenant.json.
const (
	Solo Profile = "solo"
	Team Profile = "team"
)

// ProfileFor is the profile of a tenant's `governance` setting: "team" or, by default, solo.
func ProfileFor(governance string) Profile {
	if governance == "team" {
		return Team
	}
	return Solo
}

// MaxReturns is how many times review may send a task back to Builder; the next one escalates.
const MaxReturns = 3

// Task is what the machine needs to know about a task.
type Task struct {
	State   State
	Profile Profile
	Returns int // review returns so far
	// NeedsHumanReview is the review policy's verdict for this task (design section 11).
	NeedsHumanReview bool
	// BudgetExhausted is true once iterations, tokens or hours are used up.
	BudgetExhausted bool
	// StoppedIn and StoppedBy are the state an escalated task left and the event that moved it,
	// so Continue resumes the step that stopped (see continueTo).
	StoppedIn State
	StoppedBy Event
}

// ErrNotAllowed means the event does not apply in the task's state.
var ErrNotAllowed = errors.New("flow: transition not allowed")

type edge struct {
	from State
	on   Event
}

var edges = map[edge]State{
	{Idea, LeadStarted}:           Grilling,
	{Grilling, DocsDrafted}:       DocChecks,
	{DocChecks, DocFindings}:      Grilling,
	{DocChecks, DocLoopPassed}:    Spec,
	{Spec, Edit}:                  Grilling,
	{Spec, AskReview}:             DesignReview,
	{Spec, Approve}:               Queued,
	{Spec, Reject}:                Rejected,
	{DesignReview, Comments}:      Grilling,
	{DesignReview, Approve}:       Queued,
	{Queued, DepsClosed}:          Building,
	{Queued, DepCanceled}:         Blocked,
	{Blocked, BlockDecided}:       Queued,
	{Building, PROpened}:          Checks,
	{Building, ResearchNeeded}:    Grilling,
	{Checks, Findings}:            Building,
	{Checks, AllGreen}:            Review,
	{Review, Returned}:            Building,
	{Review, VerifierOK}:          Preview,
	{Review, VerifierUnavailable}: Preview,
	{Preview, EnvUp}:              Acceptance,
	{Preview, EnvFailedCode}:      Building,
	{Preview, InfraFailed}:        Escalated,
	{Acceptance, ScenarioFailed}:  Building,
	{Acceptance, Accepted}:        Ready, // or HumanReview, see Next
	{HumanReview, RequestChanges}: Building,
	{HumanReview, Approve}:        Ready,
	{Ready, Merge}:                Merging,
	{Ready, HandOff}:              HandedOff,
	{Ready, ReviewRequired}:       HumanReview,
	{Ready, Rollback}:             Canceled,
	{HandedOff, TeamMerged}:       MergedByTeam,
	{HandedOff, RequestChanges}:   Building,
	{HandedOff, PRClosed}:         Canceled,
	{Merging, TrainConflict}:      Checks,
	{Merging, ReviewRequired}:     HumanReview,
	{Merging, ReleaseDone}:        Released,
	{Merging, ReleaseFailed}:      RolledBack,
	{Merging, InfraFailed}:        Escalated,
	{Released, Rollback}:          RolledBack,
	{RolledBack, RevertMerged}:    Building,
	{Escalated, Continue}:         Building,
	{Escalated, Revisit}:          Grilling,
	{Escalated, Cancel}:           Canceled,
	{Blocked, Cancel}:             Canceled,
}

// HasPR says whether a task in this state may have an open pull request that someone else can
// merge or close: from the first push on until the train takes over.
func HasPR(s State) bool {
	switch s { //nolint:exhaustive // the other states have no pull request, or the train owns it
	case Building, Checks, Review, Preview, Acceptance, HumanReview, Ready:
		return true
	}
	return false
}

// Terminal reports whether no event can move the task any more.
func Terminal(s State) bool {
	return s == Rejected || s == Canceled || s == MergedByTeam
}

// returnEvents send work back to Builder; with an exhausted budget they escalate instead.
var returnEvents = map[Event]bool{
	Findings: true, Returned: true, EnvFailedCode: true, ScenarioFailed: true,
	RequestChanges: true, TrainConflict: true,
}

// working states spend the task budget.
var working = map[State]bool{
	Building: true, Checks: true, Review: true, Preview: true, Acceptance: true, Merging: true,
}

// Next returns the state after the event, or ErrNotAllowed.
func Next(t Task, e Event) (State, error) {
	if Terminal(t.State) {
		return "", fmt.Errorf("%w: %s is terminal", ErrNotAllowed, t.State)
	}
	// Cancel works from any active state (the tracker or /ns cancel), except after release,
	// where only a rollback undoes the change.
	if e == Cancel && t.State != Released && t.State != RolledBack {
		return Canceled, nil
	}
	// A pull request merged or closed on the code host ends the task wherever it waits for it.
	if (e == MergedOutside || e == ClosedOutside) && HasPR(t.State) {
		if e == MergedOutside {
			return MergedByTeam, nil
		}
		return Canceled, nil
	}
	if e == BudgetExhausted || e == JobFailed || e == Escalate {
		if !working[t.State] {
			return "", fmt.Errorf("%w: %s escalates only from work, not from %s", ErrNotAllowed, e, t.State)
		}
		return Escalated, nil
	}
	to, ok := edges[edge{t.State, e}]
	if !ok {
		return "", fmt.Errorf("%w: %s on %s", ErrNotAllowed, e, t.State)
	}
	switch {
	case e == Merge && t.Profile != Solo:
		return "", fmt.Errorf("%w: only the solo profile merges", ErrNotAllowed)
	case e == HandOff && t.Profile != Team:
		return "", fmt.Errorf("%w: only the team profile hands off", ErrNotAllowed)
	case e == Returned && t.Returns >= MaxReturns:
		return Escalated, nil
	case returnEvents[e] && t.BudgetExhausted:
		return Escalated, nil
	case e == Accepted && t.NeedsHumanReview:
		return HumanReview, nil
	case e == Continue:
		return continueTo(t), nil
	}
	return to, nil
}

// continueTo is where Continue takes an escalated task. When the Verifier asked for a person, or
// its job failed, in review or acceptance, the Verifier runs again on the same head: Builder has
// nothing to change (live check 2026-11-29: Builder "changed nothing" and the task escalated
// again). Acceptance resumes at preview, which brings the preview up again if it went away.
// Every other stop goes back to Builder.
func continueTo(t Task) State {
	if t.StoppedBy != Escalate && t.StoppedBy != JobFailed {
		return Building
	}
	switch t.StoppedIn { //nolint:exhaustive // only the Verifier's own steps resume
	case Review:
		return Review
	case Acceptance:
		return Preview
	}
	return Building
}

// Apply returns the task after the event: the new state and the updated return counter.
// Continuing or revisiting an escalated task starts a fresh budget and return count.
func Apply(t Task, e Event) (Task, error) {
	to, err := Next(t, e)
	if err != nil {
		return t, err
	}
	switch {
	case (e == Returned || e == ScenarioFailed) && to == Building:
		t.Returns++
	case t.State == Escalated && (e == Continue || e == Revisit):
		t.Returns = 0
		t.BudgetExhausted = false
	}
	t.State = to
	return t, nil
}

// strictness orders conflicting decisions that arrive at once: the stricter one wins
// (design section 7), for example Request changes in GitHub over Approve in chat.
var strictness = map[Event]int{
	Merge: 1, HandOff: 1, Approve: 2, AskReview: 3, Comments: 4, Edit: 4,
	ReviewRequired: 5, RequestChanges: 5, Reject: 6, Rollback: 7, Cancel: 8,
}

// Stricter returns the stricter of two decisions; unknown events lose to known ones.
func Stricter(a, b Event) Event {
	if strictness[b] > strictness[a] || (strictness[b] == strictness[a] && b < a) {
		return b
	}
	return a
}

// all lists every state in the order of the diagram; a test checks it against the constants.
var all = []State{
	Idea, Grilling, DocChecks, Spec, DesignReview, Queued, Blocked, Building, Checks, Review,
	Preview, Acceptance, HumanReview, Ready, Merging, Released, RolledBack, HandedOff,
	MergedByTeam, Escalated, Rejected, Canceled,
}

// All returns every state in the order of the diagram, as a fresh copy.
func All() []State { return slices.Clone(all) }

// traits is what a state means outside the state machine. Every package that groups states
// asks these instead of listing them, so a new state is classified once, here.
type traits struct {
	driven     bool // the conductor advances it on every tick
	slot       bool // an agent or a preview works on it: it takes a capacity slot (section 7, "Capacity")
	inProgress bool // the factory, not a person, has the next step (the digest's "working")
	waitOwner  bool // the owner's decision is the next step
	ended      bool // finished: no event moves it, except a rollback of a released task
}

// traits has no default case: the exhaustive linter fails until a new state is classified.
func (s State) traits() traits {
	switch s {
	case Idea:
		return traits{driven: true}
	case Grilling, DocChecks:
		return traits{driven: true, inProgress: true}
	case Spec, DesignReview:
		return traits{waitOwner: true}
	case Queued, Merging:
		return traits{driven: true, inProgress: true}
	case Building, Checks, Review, Preview, Acceptance:
		return traits{driven: true, slot: true, inProgress: true}
	case HumanReview, Ready:
		return traits{driven: true, waitOwner: true}
	case HandedOff, RolledBack:
		return traits{driven: true}
	case Escalated:
		return traits{waitOwner: true}
	case Blocked:
		return traits{}
	case Released, MergedByTeam, Rejected, Canceled:
		return traits{ended: true}
	}
	return traits{}
}

// Driven reports whether the conductor advances a task in this state on every tick. Everything
// else waits for Lead, for a person or for a later phase.
func (s State) Driven() bool { return s.traits().driven }

// TakesSlot reports whether a task in this state takes one of the tenant's capacity slots. A task
// that waits for a person, is accepted (the merge train needs no agent) or has not started takes none.
func (s State) TakesSlot() bool { return s.traits().slot }

// InProgress reports whether the factory, not a person, has the next step of a task in this
// state. It is not the budget's working set, which counts only agent and preview states.
func (s State) InProgress() bool { return s.traits().inProgress }

// WaitsForOwner reports whether the owner's decision is the next step.
func (s State) WaitsForOwner() bool { return s.traits().waitOwner }

// Ended reports whether the task is finished. Only a released task moves again, by a rollback.
func (s State) Ended() bool { return s.traits().ended }

// Select returns, in diagram order, the states that keep reports true.
func Select(keep func(State) bool) []State {
	var out []State
	for _, s := range all {
		if keep(s) {
			out = append(out, s)
		}
	}
	return out
}

// Names returns the stored names of Select(keep): the form the book's queries take.
func Names(keep func(State) bool) []string {
	var out []string
	for _, s := range Select(keep) {
		out = append(out, string(s))
	}
	return out
}

// Every keeps every state.
func Every(State) bool { return true }

// Open keeps the states of a task that is not finished.
func Open(s State) bool { return !s.Ended() }

// Events returns every event in the order of the constants, as a fresh copy.
func Events() []Event { return slices.Clone(eventList) }

// eventList lists every event in the order of the constants; a test checks it against them.
var eventList = []Event{
	LeadStarted, DocsDrafted, DocFindings, DocLoopPassed, Edit, AskReview, Approve, Reject, Comments,
	DepsClosed, DepCanceled, BlockDecided, PROpened, Findings, AllGreen, Returned, VerifierOK, EnvUp,
	EnvFailedCode, InfraFailed, ScenarioFailed, Accepted, ReviewRequired, RequestChanges, Merge, HandOff,
	TeamMerged, PRClosed, VerifierUnavailable, MergedOutside, ClosedOutside, TrainConflict, ReleaseDone,
	Rollback, ReleaseFailed, RevertMerged, BudgetExhausted, JobFailed, Escalate, Continue, Revisit,
	ResearchNeeded, Cancel,
}

// Edge is one way a task goes from a state to another: the event and the state it reaches.
type Edge struct {
	From State
	On   Event
	To   State
}

// Edges lists every (state, event, state) that Next allows, for both profiles and with the
// conditions that change the target (review verdict, spent budget, returns): the graph a reader
// draws comes from the machine, not from a list kept beside it. Order follows All and the events.
func Edges() []Edge {
	var out []Edge
	seen := map[[3]string]bool{}
	for _, s := range all {
		for _, e := range eventList {
			for _, t := range variants(s) {
				to, err := Next(t, e)
				if err != nil {
					continue
				}
				k := [3]string{string(s), string(e), string(to)}
				if !seen[k] {
					seen[k] = true
					out = append(out, Edge{From: s, On: e, To: to})
				}
			}
		}
	}
	return out
}

// variants are the task shapes whose answers differ: each profile, a review verdict, a spent
// budget, the last return, and a stop in review or acceptance.
func variants(s State) []Task {
	var out []Task
	for _, p := range []Profile{Solo, Team} {
		base := Task{State: s, Profile: p}
		out = append(out, base,
			Task{State: s, Profile: p, NeedsHumanReview: true},
			Task{State: s, Profile: p, BudgetExhausted: true},
			Task{State: s, Profile: p, Returns: MaxReturns},
			Task{State: s, Profile: p, StoppedBy: Escalate, StoppedIn: Review},
			Task{State: s, Profile: p, StoppedBy: Escalate, StoppedIn: Acceptance})
	}
	return out
}
