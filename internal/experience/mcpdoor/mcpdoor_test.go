package mcpdoor_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/experience/mcpdoor"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

type backend struct {
	replies  []string
	approved []int64
	cards    []int
	resumed  []int64
	canceled []int64
	since    time.Time
	err      error
}

func (b *backend) Status(context.Context) ([]doors.TaskLine, error) {
	return []doors.TaskLine{{ID: 3, Title: "Add CSV export", State: "grilling"}}, nil
}

func (b *backend) Inbox(context.Context) ([]doors.Pending, error) {
	return []doors.Pending{{TaskID: 3, Title: "Add CSV export", Version: 2, Kind: chatapi.CardQuestion, Text: "Which columns?"}}, nil
}

func (b *backend) AddIdea(_ context.Context, _, text string) (int64, string, error) {
	return 9, text, b.err
}

func (b *backend) Reply(_ context.Context, _ int64, text string) error {
	b.replies = append(b.replies, text)
	return b.err
}

func (b *backend) Approve(_ context.Context, task int64, card int) error {
	b.approved = append(b.approved, task)
	b.cards = append(b.cards, card)
	return b.err
}

func (b *backend) Continue(_ context.Context, task int64, card int) error {
	b.resumed = append(b.resumed, task)
	b.cards = append(b.cards, card)
	return b.err
}

func (b *backend) Cancel(_ context.Context, task int64) error {
	b.canceled = append(b.canceled, task)
	return b.err
}

func (b *backend) Task(_ context.Context, task int64) (summary.TaskLine, error) {
	return summary.TaskLine{ID: task, Title: "Add CSV export", State: "released", PR: 12}, b.err
}

func (b *backend) Timeline(_ context.Context, task int64) ([]summary.Entry, error) {
	return []summary.Entry{{At: time.Unix(0, 0).UTC(), Who: "lead", What: fmt.Sprintf("task #%d: grilling", task), Full: fmt.Sprintf("task #%d: grilling, the whole spec", task)}}, b.err
}

func (b *backend) Recent(_ context.Context, since time.Time) ([]summary.TaskLine, error) {
	b.since = since
	return []summary.TaskLine{{ID: 8, Title: "Fix the footer", State: "released", PR: 11}}, b.err
}

func (b *backend) Digest(context.Context) (summary.SentDigest, error) {
	return summary.SentDigest{Text: "2 pull requests merged", At: time.Unix(0, 0).UTC()}, b.err
}

func (b *backend) Counters(_ context.Context, since time.Time) (summary.Counters, error) {
	b.since = since
	return summary.Counters{Since: since, Jobs: 4, Tokens: 1200, CostUSD: 0.5}, b.err
}

// connect plays a client over an in-memory transport.
func connect(t *testing.T, b mcpdoor.Backend, o mcpdoor.Options) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	server, client := mcp.NewInMemoryTransports()
	srv := mcpdoor.New(b, o)
	ss, err := srv.Connect(ctx, server, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, client, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args any) (*mcp.CallToolResult, error) {
	t.Helper()
	return cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
}

func TestToolsAreThinWrappersOverTheBackend(t *testing.T) {
	t.Parallel()
	b := &backend{}
	cs := connect(t, b, mcpdoor.Options{})

	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if strings.Join(names, ",") != "approve,cancel,continue,counters,digest,inbox,recent,reply,status,task_add,task_timeline" {
		t.Fatalf("tools: %v", names)
	}

	res, err := call(t, cs, mcpdoor.ToolInbox, map[string]any{})
	if err != nil || res.IsError {
		t.Fatalf("inbox: %v %+v", err, res)
	}
	var inbox struct{ Cards []struct{ Text string } }
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &inbox); err != nil || len(inbox.Cards) != 1 || inbox.Cards[0].Text != "Which columns?" {
		t.Fatalf("inbox result: %s %v", raw, err)
	}

	if res, err := call(t, cs, mcpdoor.ToolReply, map[string]any{"task": 3, "text": "All columns"}); err != nil || res.IsError {
		t.Fatalf("reply: %v %+v", err, res)
	}
	if res, err := call(t, cs, mcpdoor.ToolApprove, map[string]any{"task": 3, "card": 5}); err != nil || res.IsError {
		t.Fatalf("approve: %v %+v", err, res)
	}
	if res, err := call(t, cs, mcpdoor.ToolTaskAdd, map[string]any{"text": "Add CSV export"}); err != nil || res.IsError {
		t.Fatalf("task_add: %v %+v", err, res)
	}
	if res, err := call(t, cs, mcpdoor.ToolStatus, map[string]any{}); err != nil || res.IsError {
		t.Fatalf("status: %v %+v", err, res)
	}
	if len(b.replies) != 1 || b.replies[0] != "All columns" || len(b.approved) != 1 || b.approved[0] != 3 || b.cards[0] != 5 {
		t.Fatalf("backend saw replies %v approved %v on cards %v", b.replies, b.approved, b.cards)
	}
}

// TestDecisionToolsPassTheTaskAndCard: continue and cancel reach the backend as called.
func TestDecisionToolsPassTheTaskAndCard(t *testing.T) {
	t.Parallel()
	b := &backend{}
	cs := connect(t, b, mcpdoor.Options{})
	if res, err := call(t, cs, mcpdoor.ToolContinue, map[string]any{"task": 4, "card": 6}); err != nil || res.IsError {
		t.Fatalf("continue: %v %+v", err, res)
	}
	if res, err := call(t, cs, mcpdoor.ToolCancel, map[string]any{"task": 5}); err != nil || res.IsError {
		t.Fatalf("cancel: %v %+v", err, res)
	}
	if !slices.Equal(b.resumed, []int64{4}) || !slices.Equal(b.cards, []int{6}) || !slices.Equal(b.canceled, []int64{5}) {
		t.Fatalf("backend saw continue %v on cards %v, cancel %v", b.resumed, b.cards, b.canceled)
	}
}

// TestContinueNeedsACard: like an approval, a Continue names the card it read.
func TestContinueNeedsACard(t *testing.T) {
	t.Parallel()
	b := &backend{}
	cs := connect(t, b, mcpdoor.Options{})
	if res, err := call(t, cs, mcpdoor.ToolContinue, map[string]any{"task": 3}); err == nil && !res.IsError {
		t.Error("a continue without a card was accepted")
	}
	if len(b.resumed) != 0 {
		t.Fatalf("the backend continued %v", b.resumed)
	}
}

// TestApproveNeedsACard: an MCP approval names the card it read; without one it would approve
// whatever card waits now.
func TestApproveNeedsACard(t *testing.T) {
	t.Parallel()
	b := &backend{}
	cs := connect(t, b, mcpdoor.Options{})
	for name, args := range map[string]map[string]any{"no card": {"task": 3}, "card 0": {"task": 3, "card": 0}} {
		if res, err := call(t, cs, mcpdoor.ToolApprove, args); err == nil && !res.IsError {
			t.Errorf("%s: the approval was accepted", name)
		}
	}
	if len(b.approved) != 0 {
		t.Fatalf("the backend approved %v", b.approved)
	}
}

func TestABackendErrorIsAToolError(t *testing.T) {
	t.Parallel()
	cs := connect(t, &backend{err: errors.New("task 3 waits for nothing")}, mcpdoor.Options{})
	res, err := call(t, cs, mcpdoor.ToolApprove, map[string]any{"task": 3, "card": 1})
	if err != nil {
		t.Fatalf("a refused approval must reach the client as a tool result, got a protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("result: %+v", res)
	}
}

func TestAllowedLimitsTheTools(t *testing.T) {
	t.Parallel()
	cs := connect(t, &backend{}, mcpdoor.Options{Allowed: map[string]bool{mcpdoor.ToolStatus: true}})
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != mcpdoor.ToolStatus {
		t.Fatalf("tools: %+v %v", tools, err)
	}
	if _, err := call(t, cs, mcpdoor.ToolApprove, map[string]any{"task": 3}); err == nil {
		t.Fatal("a tool that is not offered was called")
	}
}

// TestReadToolsShowTheBook: the read tools pass the backend's answer through and ask for the
// counters of the last 24 hours.
func TestReadToolsShowTheBook(t *testing.T) {
	t.Parallel()
	b := &backend{}
	cs := connect(t, b, mcpdoor.Options{})
	for _, tt := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{mcpdoor.ToolTimeline, map[string]any{"task": 7}, `"pr":12,"state":"released"`},
		{mcpdoor.ToolTimeline, map[string]any{"task": 7, "full": true}, "task #7: grilling, the whole spec"},
		{mcpdoor.ToolDigest, map[string]any{}, "2 pull requests merged"},
		{mcpdoor.ToolCounters, map[string]any{}, `"tokens":1200`},
	} {
		res, err := call(t, cs, tt.tool, tt.args)
		if err != nil || res.IsError {
			t.Fatalf("%s: %v %+v", tt.tool, err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		if !strings.Contains(string(raw), tt.want) {
			t.Errorf("%s: %s, want %s", tt.tool, raw, tt.want)
		}
	}
	if d := time.Since(b.since); d < 24*time.Hour || d > 25*time.Hour {
		t.Errorf("counters window starts %v ago, want 24 hours", d)
	}
}

// TestRecentLooksBackAWeekAtMostAMonth: finished tasks stay findable without their number.
func TestRecentLooksBackAWeekAtMostAMonth(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		args map[string]any
		days int
	}{{map[string]any{}, 7}, {map[string]any{"days": 2}, 2}, {map[string]any{"days": 400}, 30}} {
		b := &backend{}
		cs := connect(t, b, mcpdoor.Options{})
		res, err := call(t, cs, mcpdoor.ToolRecent, tt.args)
		if err != nil || res.IsError {
			t.Fatalf("recent %v: %v %+v", tt.args, err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		if !strings.Contains(string(raw), `"pr":11`) {
			t.Errorf("recent: %s", raw)
		}
		want := time.Now().AddDate(0, 0, -tt.days)
		if d := b.since.Sub(want); d < -time.Minute || d > time.Minute {
			t.Errorf("recent %v looks back to %v, want %v", tt.args, b.since, want)
		}
	}
}
