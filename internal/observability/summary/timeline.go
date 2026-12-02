package summary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// ErrNoTask means the tenant has no task with that id.
var ErrNoTask = errors.New("no such task")

// Entry is one line of a task's timeline: when, who, what. What is cut to one terminal line;
// Full is the whole text, up to maxFull, of an event the owner, Lead or the conductor wrote
// (fullKinds), and empty for any other line.
type Entry struct {
	At   time.Time
	Who  string
	What string
	Full string
}

// Timeline reads a task's events and jobs from the book and returns them in time order.
func Timeline(ctx context.Context, pool *pgxpool.Pool, tenant string, taskID int64) ([]Entry, error) {
	q := bookdb.New(pool)
	task, err := q.GetTask(ctx, taskID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && task.Tenant != tenant) {
		return nil, fmt.Errorf("summary: task #%d: %w", taskID, ErrNoTask)
	}
	if err != nil {
		return nil, fmt.Errorf("summary: task #%d: %w", taskID, err)
	}
	events, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: taskID, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("summary: events: %w", err)
	}
	jobs, err := q.AllTaskJobs(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("summary: jobs: %w", err)
	}
	return BuildTimeline(events, jobs), nil
}

// MaskedTimeline is Timeline for text that leaves the host: mask runs on every text before it is
// cut (see BuildMaskedTimeline).
func MaskedTimeline(ctx context.Context, pool *pgxpool.Pool, tenant string, taskID int64, mask Mask) ([]Entry, error) {
	q := bookdb.New(pool)
	if _, err := TaskOf(ctx, pool, tenant, taskID); err != nil {
		return nil, err
	}
	events, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: taskID, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("summary: events: %w", err)
	}
	jobs, err := q.AllTaskJobs(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("summary: jobs: %w", err)
	}
	return BuildMaskedTimeline(events, jobs, mask), nil
}

// maxDetail bounds the text of one line, so a long error does not flood the terminal.
const maxDetail = 160

// maxFull bounds the full text of one entry: a whole spec fits, a runaway log does not.
const maxFull = 8000

// fullKinds are the events whose whole text a reader may ask for: what the owner, Lead and the
// conductor wrote about the task. Worker events and job results never get a full text, since they
// carry tool output from the agent's run.
var fullKinds = []string{"task_created", "owner_message", "lead.reply", "lead.spec", "handoff", "builder.returned", "patch.rejected"}

// Mask hides secrets in a text before it is cut, so a secret across a cut cannot leak in part.
type Mask func(string) string

// entry is a timeline line. text is masked, then cut to one line; full, when not empty, is masked,
// then cut to maxFull, keeping its line breaks.
func entry(at time.Time, who, text, full string, mask Mask) Entry {
	e := Entry{At: at, Who: mask(who), What: clip(mask(text))}
	if full != "" {
		full = mask(full)
		if r := []rune(full); len(r) > maxFull {
			full = string(r[:maxFull]) + "..."
		}
		e.Full = full
	}
	return e
}

// BuildTimeline merges events and jobs into one list in time order. Each job gives a line when
// it was queued and one when it ended, with its exit, time, tokens, cost and, unless it was
// done, the reason from its result.
func BuildTimeline(events []bookdb.BookEvent, jobs []bookdb.BookJob) []Entry {
	return BuildMaskedTimeline(events, jobs, func(s string) string { return s })
}

// BuildMaskedTimeline is BuildTimeline for text that leaves the host: mask runs on every text
// before it is cut.
func BuildMaskedTimeline(events []bookdb.BookEvent, jobs []bookdb.BookJob, mask Mask) []Entry {
	var out []Entry
	for _, e := range events {
		out = append(out, entry(e.CreatedAt.Time, e.Actor, eventText(e), fullText(e), mask))
	}
	for _, j := range jobs {
		name := fmt.Sprintf("job %d", j.ID)
		out = append(out, entry(j.CreatedAt.Time, j.Role, fmt.Sprintf("%s queued on %s%s", name, j.Provider, asked(j.Payload)), "", mask))
		switch {
		case j.FinishedAt.Valid:
			out = append(out, entry(j.FinishedAt.Time, j.Role, name+" "+jobEnd(j), "", mask))
		case j.State == "running" && j.StartedAt.Valid:
			out = append(out, entry(j.StartedAt.Time, j.Role, fmt.Sprintf("%s running, attempt %d", name, j.Attempt), "", mask))
		case j.State != "queued" && j.State != "running":
			// A canceled job keeps no end time: say so at the last time it has.
			when := j.CreatedAt.Time
			if j.StartedAt.Valid {
				when = j.StartedAt.Time
			}
			out = append(out, entry(when, j.Role, name+" "+j.State+" (no end time)", "", mask))
		}
	}
	slices.SortStableFunc(out, func(a, b Entry) int { return a.At.Compare(b.At) })
	return out
}

func eventText(e bookdb.BookEvent) string {
	var p map[string]any
	_ = json.Unmarshal(e.Payload, &p)
	if e.Kind == "task.moved" {
		return fmt.Sprintf("%v -> %v (%v)", p["from"], p["to"], p["event"])
	}
	if len(p) == 0 {
		return e.Kind
	}
	return e.Kind + " " + string(e.Payload)
}

// fullText is the whole text of an event of fullKinds: its `text` or `note` field with its line
// breaks, else its payload as JSON. Other events have none.
func fullText(e bookdb.BookEvent) string {
	if !slices.Contains(fullKinds, e.Kind) {
		return ""
	}
	var p map[string]any
	_ = json.Unmarshal(e.Payload, &p)
	for _, k := range []string{"text", "note"} {
		if v, ok := p[k].(string); ok && v != "" {
			return e.Kind + " " + v
		}
	}
	// One "key: value" line per field, strings as they are: the masker then sees a secret
	// unescaped, as it was written, not as JSON escapes it.
	keys := slices.Sorted(maps.Keys(p))
	lines := []string{e.Kind}
	for _, k := range keys {
		v, ok := p[k].(string)
		if !ok {
			b, _ := json.Marshal(p[k]) //nolint:errchkjson // a decoded JSON value always encodes
			v = string(b)
		}
		lines = append(lines, k+": "+v)
	}
	return strings.Join(lines, "\n")
}

func jobEnd(j bookdb.BookJob) string {
	exit := j.State
	if j.ExitReason.Valid {
		exit = j.ExitReason.String
	}
	parts := []string{exit}
	if j.StartedAt.Valid {
		took := "after " + j.FinishedAt.Time.Sub(j.StartedAt.Time).Round(time.Second).String()
		if j.Attempt > 1 {
			// A requeued job keeps its first start, so the time covers every attempt.
			took += fmt.Sprintf(" over %d attempts", j.Attempt)
		}
		parts = append(parts, took)
	}
	var u struct {
		InputTokens  int     `json:"input_tokens"`
		OutputTokens int     `json:"output_tokens"`
		CacheRead    int     `json:"cache_read_tokens"`
		CostUSD      float64 `json:"cost_usd"`
		Model        string  `json:"model"`
	}
	_ = json.Unmarshal(j.Usage, &u)
	if u.Model != "" {
		parts = append(parts, "ran "+u.Model)
	}
	if u.InputTokens+u.OutputTokens > 0 {
		parts = append(parts, fmt.Sprintf("%d tokens", u.InputTokens+u.OutputTokens))
	}
	if u.CacheRead > 0 {
		// Every model call re-reads the whole context from the cache, so this is where the spend
		// of a long session hides; the budget counts only the line above.
		// Claude reports cache reads apart from the tokens above, Codex inside them.
		parts = append(parts, fmt.Sprintf("%d read from cache", u.CacheRead))
	}
	if u.CostUSD > 0 {
		parts = append(parts, fmt.Sprintf("$%.2f", u.CostUSD))
	}
	text := strings.Join(parts, ", ")
	if exit != "done" {
		if why := reason(j.Result); why != "" {
			text += ": " + why
		}
	}
	return text
}

// asked is the model and effort the job asked for, from its payload: " (model, effort)".
func asked(payload []byte) string {
	var p struct{ Model, Effort string }
	_ = json.Unmarshal(payload, &p)
	var parts []string
	for _, v := range []string{p.Model, p.Effort} {
		if v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// reason picks the why of a job that did not finish well: the supervisor's stop or the
// harness error, else nothing.
func reason(result []byte) string {
	var r map[string]any
	if json.Unmarshal(result, &r) != nil {
		return ""
	}
	for _, k := range []string{"stopped", "error"} {
		if s, ok := r[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func clip(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= maxDetail {
		return s
	}
	return strings.ToValidUTF8(s[:maxDetail], "") + "..."
}

// FormatTimeline renders a timeline, one line per entry, in the given time zone.
func FormatTimeline(taskID int64, entries []Entry, loc *time.Location) string {
	if len(entries) == 0 {
		return fmt.Sprintf("task #%d has no events yet\n", taskID)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "task #%d\n", taskID)
	for _, e := range entries {
		fmt.Fprintf(&b, "%s  %-10s %s\n", e.At.In(loc).Format("2006-01-02 15:04:05"), e.Who, e.What)
	}
	return b.String()
}
