// Package outcome writes one task_outcome document for each task that ended (design section 13):
// what was asked, what the spec promised, what the owner answered, how it ended and why, built by
// code from the book. A later end of the same task supersedes the earlier document, so search
// finds only the newest.
package outcome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Kind is the document kind of a task outcome.
const Kind = "task_outcome"

// ends are the task states that write an outcome. A task that leaves one (an escalated task
// continued) writes a new outcome when it ends again.
var ends = []string{"released", "merged_by_team", "handed_off", "canceled", "rejected", "escalated", "rolled_back"}

// Bounds of an outcome's text.
const (
	maxBody     = 4000
	maxLine     = 300
	maxAnswers  = 5
	maxRules    = 10
	maxCriteria = 12
)

// Writer writes outcomes into the index.
type Writer struct {
	Pool *pgxpool.Pool
}

// Sweep writes the outcome of up to batch ended tasks of the tenant that have none for their
// current version, newest first. Tasks that ended before outcomes existed are found the same way,
// so the first sweeps are the backfill. It returns how many it wrote.
func (w Writer) Sweep(ctx context.Context, tenant string, batch int) (int, error) {
	rows, err := w.Pool.Query(ctx, `SELECT t.id FROM book.tasks t
		WHERE t.tenant = $1 AND t.state = ANY($2)
		  AND NOT EXISTS (SELECT 1 FROM book.documents d
		    WHERE d.tenant = t.tenant AND d.kind = $3 AND d.source_url = 'task:' || t.id
		      AND d.status = 'active' AND d.provenance->>'version' = t.version::text)
		   OR t.tenant = $1 AND t.state = ANY($2) AND (SELECT count(*) FROM book.documents d
		    WHERE d.tenant = t.tenant AND d.kind = $3 AND d.source_url = 'task:' || t.id AND d.status = 'active') > 1
		ORDER BY t.updated_at DESC, t.id DESC LIMIT $4`, tenant, ends, Kind, batch)
	if err != nil {
		return 0, fmt.Errorf("outcome: %w", err)
	}
	ids, err := collectIDs(rows)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, id := range ids {
		if err := w.write(ctx, tenant, id); err != nil {
			errs = append(errs, err) // one bad task must not hold back the others
			continue
		}
		n++
	}
	return n, errors.Join(errs...)
}

func collectIDs(rows pgx.Rows) ([]int64, error) {
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("outcome: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("outcome: %w", err)
	}
	return ids, nil
}

// write builds the task's outcome, adds it and supersedes the task's earlier outcomes.
func (w Writer) write(ctx context.Context, tenant string, id int64) error {
	f, err := w.facts(ctx, tenant, id)
	if err != nil {
		return err
	}
	prov, err := json.Marshal(struct {
		Task    int64  `json:"task"`
		Version int32  `json:"version"`
		State   string `json:"state"`
	}{id, f.version, f.state})
	if err != nil {
		return fmt.Errorf("outcome: task %d: %w", id, err)
	}
	source := "task:" + strconv.FormatInt(id, 10)
	// One transaction: a new outcome without the supersede would leave two active outcomes.
	// Outcomes are full text only; no embedder is configured on any instance (design section 13).
	return pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		var doc int64
		if err := tx.QueryRow(ctx, `INSERT INTO book.documents (tenant, kind, source_url, title, body, quoted_at, provenance)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, tenant, Kind, source, f.title, body(f), f.ended, prov).Scan(&doc); err != nil {
			return fmt.Errorf("outcome: task %d: %w", id, err)
		}
		if _, err := tx.Exec(ctx, `UPDATE book.documents SET status = 'superseded', superseded_by = $4
			WHERE tenant = $1 AND kind = $2 AND source_url = $3 AND status = 'active' AND id <> $4`, tenant, Kind, source, doc); err != nil {
			return fmt.Errorf("outcome: task %d: supersede: %w", id, err)
		}
		return nil
	})
}

// record is what an outcome says, read from the book.
type record struct {
	title, state, repo, request, goal, move, why string
	version                                      int32
	pr                                           int32
	criteria, answers, rules                     []string
	jobs                                         map[string]int
	cost                                         float64
	ended                                        time.Time
}

// event is one book event of the task.
type event struct {
	kind    string
	payload []byte
	at      time.Time
}

func (w Writer) facts(ctx context.Context, tenant string, id int64) (record, error) {
	var f record
	var pr *int32
	if err := w.Pool.QueryRow(ctx, `SELECT title, state, repo, version, pr_number, updated_at FROM book.tasks WHERE tenant = $1 AND id = $2`,
		tenant, id).Scan(&f.title, &f.state, &f.repo, &f.version, &pr, &f.ended); err != nil {
		return f, fmt.Errorf("outcome: task %d: %w", id, err)
	}
	if pr != nil {
		f.pr = *pr
	}
	events, err := w.events(ctx, tenant, id)
	if err != nil {
		return f, err
	}
	f.fromEvents(events)
	if f.goal == "" && f.criteria == nil {
		if parent := expandedFrom(events); parent != 0 {
			pe, err := w.events(ctx, tenant, parent)
			if err != nil {
				return f, err
			}
			f.spec(newestSpec(pe))
		}
	}
	if err := w.counts(ctx, tenant, id, &f); err != nil {
		return f, err
	}
	return f, nil
}

func (w Writer) events(ctx context.Context, tenant string, id int64) ([]event, error) {
	rows, err := w.Pool.Query(ctx, `SELECT kind, payload, created_at FROM book.events WHERE tenant = $1 AND task_id = $2 ORDER BY id`, tenant, id)
	if err != nil {
		return nil, fmt.Errorf("outcome: task %d: %w", id, err)
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.kind, &e.payload, &e.at); err != nil {
			return nil, fmt.Errorf("outcome: task %d: %w", id, err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("outcome: task %d: %w", id, err)
	}
	return out, nil
}

// counts adds the task's jobs per role, their cost and the rule ids of its findings.
func (w Writer) counts(ctx context.Context, tenant string, id int64, f *record) error {
	rows, err := w.Pool.Query(ctx, `SELECT role, count(*), coalesce(sum((usage->>'cost_usd')::numeric), 0)::float8
		FROM book.jobs WHERE tenant = $1 AND task_id = $2 GROUP BY role ORDER BY role`, tenant, id)
	if err != nil {
		return fmt.Errorf("outcome: task %d: jobs: %w", id, err)
	}
	f.jobs = map[string]int{}
	for rows.Next() {
		var role string
		var n int
		var cost float64
		if err := rows.Scan(&role, &n, &cost); err != nil {
			rows.Close()
			return fmt.Errorf("outcome: task %d: jobs: %w", id, err)
		}
		f.jobs[role] = n
		f.cost += cost
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("outcome: task %d: jobs: %w", id, err)
	}
	return w.Pool.QueryRow(ctx, `SELECT coalesce(array_agg(rule_id ORDER BY rule_id), '{}') FROM
		(SELECT DISTINCT rule_id FROM book.findings WHERE tenant = $1 AND task_id = $2) r`, tenant, id).Scan(&f.rules)
}

// fromEvents reads the request, the newest spec, the owner's answers, the last move and why the
// task stopped.
func (f *record) fromEvents(events []event) {
	f.spec(newestSpec(events))
	for _, e := range events {
		switch e.kind {
		case "task_created":
			if f.request == "" {
				f.request = field(e.payload, "text")
			}
		case "owner_message":
			if t := field(e.payload, "text"); t != "" {
				f.answers = append(f.answers, t)
			}
			f.why = "" // the owner spoke after it: an earlier failure is not why the task ended
		case "task.moved":
			f.move = field(e.payload, "event")
			if !slices.Contains(ends, field(e.payload, "to")) {
				f.why = "" // the task went on: an earlier stop is not why it ended
			}
		case "lead.failed", "builder.returned", "patch.rejected":
			f.why = field(e.payload, "note")
		case "worker.job.error":
			f.why = field(e.payload, "error")
		}
	}
	if len(f.answers) > maxAnswers {
		f.answers = f.answers[len(f.answers)-maxAnswers:]
	}
}

// spec reads a lead.spec payload: the goal and each criterion as "AC-1: <then>".
func (f *record) spec(raw []byte) {
	if raw == nil {
		return
	}
	var s struct {
		Goal     string `json:"goal"`
		Criteria []struct {
			ID   string `json:"id"`
			Then string `json:"then"`
		} `json:"acceptance_criteria"`
	}
	if json.Unmarshal(raw, &s) != nil {
		return
	}
	f.goal = s.Goal
	for _, c := range s.Criteria {
		if len(f.criteria) == maxCriteria {
			break
		}
		f.criteria = append(f.criteria, strings.TrimSpace(c.ID+": "+c.Then))
	}
}

func newestSpec(events []event) []byte {
	for _, e := range slices.Backward(events) {
		if e.kind == "lead.spec" {
			return e.payload
		}
	}
	return nil
}

// expandedFrom is the task whose spec made this one, for the second and later tasks of a split
// spec (their spec.expanded event names it as "from").
func expandedFrom(events []event) int64 {
	for _, e := range events {
		if e.kind != "spec.expanded" {
			continue
		}
		var p struct {
			From int64 `json:"from"`
		}
		if json.Unmarshal(e.payload, &p) == nil && p.From != 0 {
			return p.From
		}
	}
	return 0
}

func field(raw []byte, key string) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

// body is the outcome's body: one fact per line, each capped, the whole capped at maxBody runes.
// The first line is the intent, as on the task's pull request.
func body(f record) string {
	var b strings.Builder
	line := func(label, text string) {
		if text = clip(text); text != "" {
			b.WriteString(label + text + "\n")
		}
	}
	intent := f.goal
	if strings.TrimSpace(intent) == "" {
		intent, _, _ = strings.Cut(strings.TrimSpace(f.request), "\n")
	}
	line("Intent: ", intent)
	line("Request: ", f.request)
	for _, c := range f.criteria {
		line("Criterion ", c)
	}
	for _, a := range f.answers {
		line("Owner: ", a)
	}
	result := f.state
	if f.move != "" {
		result += " (" + f.move + ")"
	}
	line("Result: ", result)
	if f.state != "released" && f.state != "merged_by_team" {
		line("Why it stopped: ", f.why)
	}
	if f.pr != 0 {
		line("Pull request: ", f.repo+"#"+strconv.Itoa(int(f.pr)))
	}
	if len(f.rules) > 0 {
		line("Findings: ", strings.Join(f.rules[:min(len(f.rules), maxRules)], ", "))
	}
	if len(f.jobs) > 0 {
		roles := make([]string, 0, len(f.jobs))
		for r, n := range f.jobs {
			roles = append(roles, r+" "+strconv.Itoa(n))
		}
		slices.Sort(roles)
		line("Jobs: ", strings.Join(roles, ", ")+fmt.Sprintf("; cost $%.2f", f.cost))
	}
	out := strings.TrimRight(b.String(), "\n")
	if utf8.RuneCountInString(out) > maxBody {
		out = string([]rune(out)[:maxBody]) + "…"
	}
	return out
}

// clip makes a text one line of at most maxLine runes.
func clip(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxLine {
		s = string(r[:maxLine]) + "…"
	}
	return s
}
