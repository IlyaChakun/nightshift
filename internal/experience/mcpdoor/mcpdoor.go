// Package mcpdoor serves the inbox doors as MCP tools (ADR 0006), on the official Go SDK.
// The tools are thin wrappers over the same calls as the terminal commands, so every door
// follows one logic path. Over stdio the client starts the process and no port opens.
package mcpdoor

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

// Backend is what the tools call: one tenant's doors, already bound to the door's source.
type Backend interface {
	Status(ctx context.Context) ([]doors.TaskLine, error)
	Inbox(ctx context.Context) ([]doors.Pending, error)
	AddIdea(ctx context.Context, repo, text string) (id int64, title string, err error)
	Reply(ctx context.Context, task int64, text string) error
	Approve(ctx context.Context, task int64, card int) error
	Continue(ctx context.Context, task int64, card int) error
	Edit(ctx context.Context, task int64, card int, note string) error
	Reject(ctx context.Context, task int64, card int, reason string) error
	Revisit(ctx context.Context, task int64, card int, note string) error
	Cancel(ctx context.Context, task int64) error
	Task(ctx context.Context, task int64) (summary.TaskLine, error)
	Timeline(ctx context.Context, task int64) ([]summary.Entry, error)
	Recent(ctx context.Context, since time.Time) ([]summary.TaskLine, error)
	Digest(ctx context.Context) (summary.SentDigest, error)
	Counters(ctx context.Context, since time.Time) (summary.Counters, error)
	Search(ctx context.Context, words string, kinds []string, limit int) ([]doors.Found, error)
	Memory(ctx context.Context) ([]doors.Fact, error)
}

// Tool names.
const (
	ToolTaskAdd = "task_add"
	ToolStatus  = "status"
	ToolInbox   = "inbox"
	ToolReply   = "reply"
	ToolApprove = "approve"
	// The other buttons of a spec card.
	ToolEdit   = "edit"
	ToolReject = "reject"
	// Decisions on a task that stopped: the buttons of its Decision needed card.
	ToolContinue = "continue"
	ToolRevisit  = "revisit"
	ToolCancel   = "cancel"
	// Read tools: they show what the book holds and change nothing.
	ToolTimeline = "task_timeline"
	ToolDigest   = "digest"
	ToolCounters = "counters"
	ToolRecent   = "recent"
	ToolSearch   = "search"
	ToolMemory   = "memory"
)

// Tools lists every tool name, as `mcp.tools_off` in tenant.yaml may name them.
func Tools() []string {
	return []string{
		ToolTaskAdd, ToolStatus, ToolInbox, ToolReply, ToolApprove, ToolEdit, ToolReject,
		ToolContinue, ToolRevisit, ToolCancel, ToolTimeline, ToolDigest, ToolCounters, ToolRecent,
		ToolSearch, ToolMemory,
	}
}

// Instructions tell a client's model how the tools fit together. MCP clients may pass them to
// the model with the tool list; the inbox description repeats the one rule that matters most.
const Instructions = `Nightshift runs coding tasks for one tenant. Lead turns an idea into a spec, Builder writes the code, gates check it, and the owner decides at a few points.

Workflow: task_add starts a task. Then call inbox: it lists every card that waits for the owner, with its kind, text, buttons and version.
- A question: answer it with reply, in the owner's words.
- A spec card (buttons approve, edit, reject): approve starts Builder, edit sends the spec back to Lead with a note, reject closes the task.
- A Decision needed card of an escalated task (continue, revisit, cancel_task): continue runs it again with a fresh budget, revisit sends the spec back to Lead with a note, and the cancel tool (the cancel_task button) ends it.
To follow up, use status (open tasks), recent (what changed, finished tasks too), task_timeline (one task's history and PR), digest and counters. To find earlier work by its words, use search; memory shows the facts the factory keeps for this project. Both only read.

Rules: call a decision tool (approve, edit, reject, continue, revisit, cancel) only on the owner's own words in this conversation, never on your own judgment. Pass the card's version exactly as inbox gave it; a card replaced since is refused, so read the inbox again and show the owner the new card. Merging to production, rollback and settings are not offered here.`

// countersWindow is the window of the counters tool, as on the Grafana dashboard.
const countersWindow = 24 * time.Hour

// Days the recent tool looks back: by default a week, at most a month.
const (
	recentDays    = 7
	maxRecentDays = 30
)

// Options tune a server. Allowed limits the tools it offers; nil offers all of them. Off turns
// tools off, as a tenant's `mcp.tools_off` does.
type Options struct {
	Version string
	Allowed map[string]bool
	Off     []string
}

type taskAddIn struct {
	Text string `json:"text" jsonschema:"the idea, in a sentence or two"`
	Repo string `json:"repo,omitempty" jsonschema:"owner/name; default the tenant's first repository"`
}

type taskAddOut struct {
	Task  int64  `json:"task"`
	Title string `json:"title"`
}

type noIn struct{}

type statusOut struct {
	Tasks []doors.TaskLine `json:"tasks"`
}

type inboxOut struct {
	Cards []doors.Pending `json:"cards"`
}

type replyIn struct {
	Task int64  `json:"task" jsonschema:"the task number"`
	Text string `json:"text" jsonschema:"the answer to the last question, or a note for Lead"`
}

type approveIn struct {
	Task int64 `json:"task" jsonschema:"the task number whose spec card is waiting"`
	Card int   `json:"card" jsonschema:"the version field of the spec card the owner read, from inbox or status; a card replaced since is refused"`
}

type continueIn struct {
	Task int64 `json:"task" jsonschema:"the task number of an escalated task"`
	Card int   `json:"card" jsonschema:"the version field of its Decision needed card, from inbox or status; a card replaced since is refused"`
}

type noteIn struct {
	Task int64  `json:"task" jsonschema:"the task number"`
	Card int    `json:"card" jsonschema:"the version field of the card the owner read, from inbox; a card replaced since is refused"`
	Note string `json:"note" jsonschema:"what Lead should change, in the owner's words; required"`
}

type rejectIn struct {
	Task   int64  `json:"task" jsonschema:"the task number whose spec card is waiting"`
	Card   int    `json:"card" jsonschema:"the version field of the spec card the owner read, from inbox; a card replaced since is refused"`
	Reason string `json:"reason,omitempty" jsonschema:"why the owner rejects it, in their words; kept on the task's history"`
}

type cancelIn struct {
	Task int64 `json:"task" jsonschema:"the task number"`
}

type okOut struct {
	OK bool `json:"ok"`
}

type timelineIn struct {
	Task int64 `json:"task" jsonschema:"the task number"`
	Full bool  `json:"full,omitempty" jsonschema:"true gives each line's whole text (a spec, Lead's reply, a handoff) instead of one short line"`
}

type recentIn struct {
	Days int `json:"days,omitempty" jsonschema:"how many days back; default 7, at most 30"`
}

type recentOut struct {
	Tasks []summary.TaskLine `json:"tasks"`
}

type searchIn struct {
	Words string   `json:"words" jsonschema:"what to look for, in the words of the request or the result"`
	Kinds []string `json:"kinds,omitempty" jsonschema:"only these kinds: task (a first request), task_outcome (how a task ended), note, learning; default all of them"`
	Limit int      `json:"limit,omitempty" jsonschema:"how many hits; default 5, at most 10"`
}

type searchOut struct {
	Hits []doors.Found `json:"hits"`
}

type memoryOut struct {
	Entries []doors.Fact `json:"entries"`
}

type timelineEntry struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	What string    `json:"what"`
}

type timelineOut struct {
	Task    int64           `json:"task"`
	Title   string          `json:"title,omitempty"`
	State   string          `json:"state,omitempty"`
	Repo    string          `json:"repo,omitempty"`
	PR      int             `json:"pr,omitempty"`
	Entries []timelineEntry `json:"entries"`
}

// New builds the server with the tools of the doors.
func New(b Backend, o Options) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "nightshift", Version: o.Version}, &mcp.ServerOptions{Instructions: Instructions})
	on := func(name string) bool {
		return (o.Allowed == nil || o.Allowed[name]) && !slices.Contains(o.Off, name)
	}
	if on(ToolTaskAdd) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolTaskAdd, Description: "Start a task from the owner's idea. Returns the task number and title. Lead answers later with a question or a spec card: read it with inbox. Refuses an empty idea or a repository the tenant does not have."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in taskAddIn) (*mcp.CallToolResult, taskAddOut, error) {
				id, title, err := b.AddIdea(ctx, in.Repo, in.Text)
				return nil, taskAddOut{Task: id, Title: title}, err
			})
	}
	if on(ToolStatus) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolStatus, Description: "List the open tasks: number, title, state and the version of the card they wait on. Finished tasks are not listed: use recent for those."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, statusOut, error) {
				tasks, err := b.Status(ctx)
				return nil, statusOut{Tasks: orEmpty(tasks)}, err
			})
	}
	if on(ToolInbox) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolInbox, Description: "Start here. List the cards that wait for the owner: Lead's questions, spec cards with the whole spec, and the Decision needed card of an escalated task. Each card has its task, kind, text, buttons and version. Show the card to the owner and act only on their words; pass the version to the decision tool."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, inboxOut, error) {
				cards, err := b.Inbox(ctx)
				return nil, inboxOut{Cards: orEmpty(cards)}, err
			})
	}
	if on(ToolReply) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolReply, Description: "Answer Lead's question, or add a note to an open task, in the owner's words. Lead reads it on its next run. Refuses an empty text and a finished task: add a new task instead."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in replyIn) (*mcp.CallToolResult, okOut, error) {
				err := b.Reply(ctx, in.Task, in.Text)
				return nil, okOut{OK: err == nil}, err
			})
	}
	if on(ToolApprove) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolApprove, Description: "Press Approve on a spec card: Builder starts on the spec. Only when the owner said so. Refuses a task without a waiting spec and a card version other than the one waiting."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in approveIn) (*mcp.CallToolResult, okOut, error) {
				if err := needCard(ToolApprove, in.Card); err != nil {
					return nil, okOut{}, err
				}
				err := b.Approve(ctx, in.Task, in.Card)
				return nil, okOut{OK: err == nil}, err
			})
	}
	addDecisionTools(s, b, on)
	addReadTools(s, b, on)
	return s
}

// needCard refuses a decision without a card version: 0 means "the card that waits now" to
// control, and a remote caller must name the card the owner read.
func needCard(tool string, card int) error {
	if card < 1 {
		return fmt.Errorf("%s needs the card version from inbox, got %d", tool, card)
	}
	return nil
}

// addDecisionTools adds the other spec buttons, and Continue, Revisit and Cancel for a task that
// stopped and waits for the owner.
func addDecisionTools(s *mcp.Server, b Backend, on func(string) bool) {
	if on(ToolEdit) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolEdit, Description: "Press Edit on a spec card: the spec goes back to Lead with the owner's note, and Lead answers with a new spec or a question in inbox. Only when the owner said so. Refuses an empty note, a task without a waiting spec and a replaced card."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in noteIn) (*mcp.CallToolResult, okOut, error) {
				if err := needCard(ToolEdit, in.Card); err != nil {
					return nil, okOut{}, err
				}
				err := b.Edit(ctx, in.Task, in.Card, in.Note)
				return nil, okOut{OK: err == nil}, err
			})
	}
	if on(ToolReject) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolReject, Description: "Press Reject on a spec card: the task is closed and nothing is built. Only when the owner said so. Refuses a task without a waiting spec and a replaced card."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in rejectIn) (*mcp.CallToolResult, okOut, error) {
				if err := needCard(ToolReject, in.Card); err != nil {
					return nil, okOut{}, err
				}
				err := b.Reject(ctx, in.Task, in.Card, in.Reason)
				return nil, okOut{OK: err == nil}, err
			})
	}
	if on(ToolContinue) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolContinue, Description: "Press Continue on the Decision needed card of an escalated task: the step that stopped runs again (the Verifier's review or acceptance when the Verifier stopped it, otherwise Builder). Only when the owner said so. Refuses a task that is not escalated and a replaced card."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in continueIn) (*mcp.CallToolResult, okOut, error) {
				if err := needCard(ToolContinue, in.Card); err != nil {
					return nil, okOut{}, err
				}
				err := b.Continue(ctx, in.Task, in.Card)
				return nil, okOut{OK: err == nil}, err
			})
	}
	if on(ToolRevisit) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolRevisit, Description: "Press Revisit the spec on the Decision needed card of an escalated task: the spec goes back to Lead with the owner's note. Only when the owner said so. Refuses an empty note, a task that is not escalated and a replaced card."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in noteIn) (*mcp.CallToolResult, okOut, error) {
				if err := needCard(ToolRevisit, in.Card); err != nil {
					return nil, okOut{}, err
				}
				err := b.Revisit(ctx, in.Task, in.Card, in.Note)
				return nil, okOut{OK: err == nil}, err
			})
	}
	if on(ToolCancel) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolCancel, Description: "Cancel a task that should not run any more, in any open state, and stop its jobs. Only when the owner said so. Refuses a task that cannot be canceled any more, such as a released one."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in cancelIn) (*mcp.CallToolResult, okOut, error) {
				err := b.Cancel(ctx, in.Task)
				return nil, okOut{OK: err == nil}, err
			})
	}
}

// addReadTools adds the tools that only read the book: one task's history, the last digest and
// the counters of the last 24 hours. They never return a transcript, a token or raw rows.
func addReadTools(s *mcp.Server, b Backend, on func(string) bool) {
	if on(ToolTimeline) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolTimeline, Description: "Show one task's history: state, repository and pull request number, its moves, its jobs with time, tokens and cost, and why a run stopped. Set full for the whole text of the owner's messages, Lead's replies, the spec and handoffs. Refuses another tenant's task."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in timelineIn) (*mcp.CallToolResult, timelineOut, error) {
				out := timelineOut{Task: in.Task, Entries: []timelineEntry{}}
				head, err := b.Task(ctx, in.Task)
				if err != nil {
					return nil, out, err
				}
				out.Title, out.State, out.Repo, out.PR = head.Title, head.State, head.Repo, head.PR
				entries, err := b.Timeline(ctx, in.Task)
				for _, e := range entries {
					what := e.What
					if in.Full && e.Full != "" {
						what = e.Full
					}
					out.Entries = append(out.Entries, timelineEntry{At: e.At, Who: e.Who, What: what})
				}
				return nil, out, err
			})
	}
	if on(ToolRecent) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolRecent, Description: "List the tasks that changed in the last days (default 7, at most 30), finished ones included: released, merged, canceled or escalated, with their pull request numbers. Newest first, at most 50. Use it to find a task whose number you do not know."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in recentIn) (*mcp.CallToolResult, recentOut, error) {
				days := in.Days
				if days <= 0 {
					days = recentDays
				}
				days = min(days, maxRecentDays)
				tasks, err := b.Recent(ctx, time.Now().AddDate(0, 0, -days))
				return nil, recentOut{Tasks: orEmpty(tasks)}, err
			})
	}
	if on(ToolDigest) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolDigest, Description: "Show the last morning digest as the owner received it: what was merged and decided overnight, and why. Empty when none was sent yet."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, summary.SentDigest, error) {
				d, err := b.Digest(ctx)
				return nil, d, err
			})
	}
	if on(ToolSearch) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolSearch, Description: "Search this project's earlier work by words: first requests of tasks, task outcomes (what was asked, the spec's criteria, how it ended, the pull request), notes and lessons. Each hit has a title, kind, source, date, a quote of at most 300 characters and unverified (true when an agent wrote it and no person approved it). Read only."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, searchOut, error) {
				hits, err := b.Search(ctx, in.Words, in.Kinds, in.Limit)
				return nil, searchOut{Hits: orEmpty(hits)}, err
			})
	}
	if on(ToolMemory) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolMemory, Description: "Show the project memory page as chat shows it: the facts the factory keeps so the owner is not asked again, each with its source and expiry (none when pinned). Read only: the owner adds a fact with /ns remember in chat."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, memoryOut, error) {
				entries, err := b.Memory(ctx)
				return nil, memoryOut{Entries: orEmpty(entries)}, err
			})
	}
	if on(ToolCounters) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolCounters, Description: "Count the last 24 hours: tasks created and finished, agent jobs, tokens, tokens read from the prompt cache, cost in USD, model-limit hits, and how often Lead's spec needed a correction (specs, clean, edits, revisits, escalations, Lead jobs sent back)."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, summary.Counters, error) {
				c, err := b.Counters(ctx, time.Now().Add(-countersWindow))
				return nil, c, err
			})
	}
}

// Serve runs the server over stdio until the client closes it or ctx ends.
func Serve(ctx context.Context, s *mcp.Server) error {
	if err := s.Run(ctx, &mcp.StdioTransport{}); err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	return nil
}

// orEmpty keeps a list in the JSON result as [] instead of null.
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// Doors binds one tenant's doors.Doors to a door source ("mcp", "mcp-remote") as a Backend.
type Doors struct {
	Doors  *doors.Doors
	Tenant config.Tenant
	Source string
}

var _ Backend = Doors{}

// Status implements Backend.
func (d Doors) Status(ctx context.Context) ([]doors.TaskLine, error) {
	return d.Doors.Status(ctx, d.Tenant)
}

// Inbox implements Backend.
func (d Doors) Inbox(ctx context.Context) ([]doors.Pending, error) {
	return d.Doors.Inbox(ctx, d.Tenant)
}

// AddIdea implements Backend.
func (d Doors) AddIdea(ctx context.Context, repo, text string) (int64, string, error) {
	task, err := d.Doors.AddIdea(ctx, d.Tenant, repo, text, d.Source)
	return task.ID, task.Title, err
}

// Reply implements Backend.
func (d Doors) Reply(ctx context.Context, task int64, text string) error {
	return d.Doors.Reply(ctx, d.Tenant, task, text, d.Source)
}

// Approve implements Backend.
func (d Doors) Approve(ctx context.Context, task int64, card int) error {
	return d.Doors.Approve(ctx, d.Tenant, task, card, d.Source)
}

// Continue implements Backend.
func (d Doors) Continue(ctx context.Context, task int64, card int) error {
	return d.Doors.Continue(ctx, d.Tenant, task, card, d.Source)
}

// Edit implements Backend.
func (d Doors) Edit(ctx context.Context, task int64, card int, note string) error {
	return d.Doors.Edit(ctx, d.Tenant, task, card, note, d.Source)
}

// Reject implements Backend.
func (d Doors) Reject(ctx context.Context, task int64, card int, reason string) error {
	return d.Doors.Reject(ctx, d.Tenant, task, card, reason, d.Source)
}

// Revisit implements Backend.
func (d Doors) Revisit(ctx context.Context, task int64, card int, note string) error {
	return d.Doors.Revisit(ctx, d.Tenant, task, card, note, d.Source)
}

// Cancel implements Backend.
func (d Doors) Cancel(ctx context.Context, task int64) error {
	return d.Doors.Cancel(ctx, d.Tenant, task, d.Source)
}

// Timeline implements Backend. Its lines quote event payloads and the reasons in job results,
// which come from agent runs, so they pass the outbox's masker as text leaving the host does,
// before they are cut, so a secret across a cut is masked whole.
func (d Doors) Timeline(ctx context.Context, task int64) ([]summary.Entry, error) {
	return summary.MaskedTimeline(ctx, d.Doors.Pool, d.Tenant.Name, task, d.masker().String)
}

// masker is the outbox's masker, or a default one without an outbox.
func (d Doors) masker() *mask.Masker {
	if d.Doors.Outbox != nil && d.Doors.Outbox.Mask != nil {
		return d.Doors.Outbox.Mask
	}
	return mask.NewMasker()
}

// Task implements Backend.
func (d Doors) Task(ctx context.Context, task int64) (summary.TaskLine, error) {
	line, err := summary.TaskOf(ctx, d.Doors.Pool, d.Tenant.Name, task)
	line.Title = d.masker().String(line.Title)
	return line, err
}

// Recent implements Backend.
func (d Doors) Recent(ctx context.Context, since time.Time) ([]summary.TaskLine, error) {
	tasks, err := summary.Recent(ctx, d.Doors.Pool, d.Tenant.Name, since)
	m := d.masker()
	for i := range tasks {
		tasks[i].Title = m.String(tasks[i].Title)
	}
	return tasks, err
}

// Digest implements Backend.
func (d Doors) Digest(ctx context.Context) (summary.SentDigest, error) {
	return summary.LatestDigest(ctx, d.Doors.Pool, d.Tenant.Name)
}

// Counters implements Backend.
func (d Doors) Counters(ctx context.Context, since time.Time) (summary.Counters, error) {
	return summary.Count(ctx, d.Doors.Pool, d.Tenant.Name, since)
}

// Search implements Backend.
func (d Doors) Search(ctx context.Context, words string, kinds []string, limit int) ([]doors.Found, error) {
	return d.Doors.Search(ctx, d.Tenant, words, kinds, limit, d.Source)
}

// Memory implements Backend.
func (d Doors) Memory(ctx context.Context) ([]doors.Fact, error) {
	return d.Doors.Memory(ctx, d.Tenant, d.Source)
}
