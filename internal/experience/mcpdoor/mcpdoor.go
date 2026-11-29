// Package mcpdoor serves the inbox doors as MCP tools (ADR 0006), on the official Go SDK.
// The tools are thin wrappers over the same calls as the terminal commands, so every door
// follows one logic path. Over stdio the client starts the process and no port opens.
package mcpdoor

import (
	"context"
	"fmt"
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
	Cancel(ctx context.Context, task int64) error
	Task(ctx context.Context, task int64) (summary.TaskLine, error)
	Timeline(ctx context.Context, task int64) ([]summary.Entry, error)
	Recent(ctx context.Context, since time.Time) ([]summary.TaskLine, error)
	Digest(ctx context.Context) (summary.SentDigest, error)
	Counters(ctx context.Context, since time.Time) (summary.Counters, error)
}

// Tool names.
const (
	ToolTaskAdd = "task_add"
	ToolStatus  = "status"
	ToolInbox   = "inbox"
	ToolReply   = "reply"
	ToolApprove = "approve"
	// Decisions on a task that stopped: the same as the Continue and Cancel buttons of its card.
	ToolContinue = "continue"
	ToolCancel   = "cancel"
	// Read tools: they show what the book holds and change nothing.
	ToolTimeline = "task_timeline"
	ToolDigest   = "digest"
	ToolCounters = "counters"
	ToolRecent   = "recent"
)

// countersWindow is the window of the counters tool, as on the Grafana dashboard.
const countersWindow = 24 * time.Hour

// Days the recent tool looks back: by default a week, at most a month.
const (
	recentDays    = 7
	maxRecentDays = 30
)

// Options tune a server. Allowed limits the tools it offers; nil offers all of them.
type Options struct {
	Version string
	Allowed map[string]bool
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
	s := mcp.NewServer(&mcp.Implementation{Name: "nightshift", Version: o.Version}, nil)
	on := func(name string) bool { return o.Allowed == nil || o.Allowed[name] }
	if on(ToolTaskAdd) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolTaskAdd, Description: "Start a task from an idea. Lead answers with a question or a spec; read it with inbox."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in taskAddIn) (*mcp.CallToolResult, taskAddOut, error) {
				id, title, err := b.AddIdea(ctx, in.Repo, in.Text)
				return nil, taskAddOut{Task: id, Title: title}, err
			})
	}
	if on(ToolStatus) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolStatus, Description: "List the open tasks and their states."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, statusOut, error) {
				tasks, err := b.Status(ctx)
				return nil, statusOut{Tasks: orEmpty(tasks)}, err
			})
	}
	if on(ToolInbox) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolInbox, Description: "Show the cards that wait for the owner's answer: Lead's questions, spec cards with the spec text, and the Decision needed card of a stopped task."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, inboxOut, error) {
				cards, err := b.Inbox(ctx)
				return nil, inboxOut{Cards: orEmpty(cards)}, err
			})
	}
	if on(ToolReply) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolReply, Description: "Answer Lead's question in an open task's thread. Say what the owner said, in their words. A finished task refuses it."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in replyIn) (*mcp.CallToolResult, okOut, error) {
				err := b.Reply(ctx, in.Task, in.Text)
				return nil, okOut{OK: err == nil}, err
			})
	}
	if on(ToolApprove) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolApprove, Description: "Approve the spec card of a task so Builder starts. Only when the owner said so."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in approveIn) (*mcp.CallToolResult, okOut, error) {
				if in.Card < 1 {
					// 0 means "the card that waits now" to control; a remote caller must name what it read.
					return nil, okOut{}, fmt.Errorf("approve needs the card version from inbox, got %d", in.Card)
				}
				err := b.Approve(ctx, in.Task, in.Card)
				return nil, okOut{OK: err == nil}, err
			})
	}
	addDecisionTools(s, b, on)
	addReadTools(s, b, on)
	return s
}

// addDecisionTools adds Continue and Cancel for a task that stopped and waits for the owner.
func addDecisionTools(s *mcp.Server, b Backend, on func(string) bool) {
	if on(ToolContinue) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolContinue, Description: "Run an escalated task again with a fresh budget, as the Continue button of its Decision needed card. Only when the owner said so."},
			func(ctx context.Context, _ *mcp.CallToolRequest, in continueIn) (*mcp.CallToolResult, okOut, error) {
				if in.Card < 1 {
					return nil, okOut{}, fmt.Errorf("continue needs the card version from inbox or status, got %d", in.Card)
				}
				err := b.Continue(ctx, in.Task, in.Card)
				return nil, okOut{OK: err == nil}, err
			})
	}
	if on(ToolCancel) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolCancel, Description: "Cancel a task that should not run any more and stop its jobs. A released task cannot be canceled. Only when the owner said so."},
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
		mcp.AddTool(s, &mcp.Tool{Name: ToolTimeline, Description: "Show one task's history: its state and pull request number, its moves, its jobs with time, tokens and cost, and why a run stopped. Set full for whole texts."},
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
		mcp.AddTool(s, &mcp.Tool{Name: ToolRecent, Description: "List the tasks that changed in the last days, finished ones included: released, merged, canceled or escalated, with their pull request numbers. Newest first, at most 50."},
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
		mcp.AddTool(s, &mcp.Tool{Name: ToolDigest, Description: "Show the last morning digest as the owner received it: what was merged and decided, and why."},
			func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, summary.SentDigest, error) {
				d, err := b.Digest(ctx)
				return nil, d, err
			})
	}
	if on(ToolCounters) {
		mcp.AddTool(s, &mcp.Tool{Name: ToolCounters, Description: "Count the last 24 hours: tasks created and finished, agent jobs, tokens, cost in USD and model-limit hits."},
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

// Cancel implements Backend.
func (d Doors) Cancel(ctx context.Context, task int64) error {
	return d.Doors.Cancel(ctx, d.Tenant, task, d.Source)
}

// Timeline implements Backend. Its lines quote event payloads and the reasons in job results,
// which come from agent runs, so they pass the outbox's masker as text leaving the host does.
func (d Doors) Timeline(ctx context.Context, task int64) ([]summary.Entry, error) {
	entries, err := summary.Timeline(ctx, d.Doors.Pool, d.Tenant.Name, task)
	m := d.masker()
	for i := range entries {
		entries[i].Who, entries[i].What, entries[i].Full = m.String(entries[i].Who), m.String(entries[i].What), m.String(entries[i].Full)
	}
	return entries, err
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
