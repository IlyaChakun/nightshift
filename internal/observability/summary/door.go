package summary

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// ErrNoDigest means no morning digest was queued for the tenant yet.
var ErrNoDigest = errors.New("no morning digest yet")

// SentDigest is the newest morning digest as the owner received it.
type SentDigest struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// LatestDigest reads the newest digest the factory queued for the tenant. The read tools of the
// remote door use it, so a question from a Claude client never calls the code host.
func LatestDigest(ctx context.Context, pool *pgxpool.Pool, tenant string) (SentDigest, error) {
	row, err := bookdb.New(pool).LatestDigest(ctx, tenant)
	if errors.Is(err, pgx.ErrNoRows) {
		return SentDigest{}, fmt.Errorf("summary: %w", ErrNoDigest)
	}
	if err != nil {
		return SentDigest{}, fmt.Errorf("summary: digest: %w", err)
	}
	return SentDigest{Text: unescape(row.Text), At: row.CreatedAt.Time}, nil
}

// unescape undoes chatapi.Escape, which the card text went through for the chat; chatapi.Unescape
// is the same, which the plane boundaries keep this package from importing.
func unescape(s string) string {
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(s)
}

// Counters are the tenant's counts for a window, the numbers behind Grafana.
type Counters struct {
	Since         time.Time `json:"since"`
	TasksCreated  int64     `json:"tasks_created"`
	TasksFinished int64     `json:"tasks_finished"`
	Jobs          int64     `json:"jobs"`
	Tokens        int64     `json:"tokens"`
	CostUSD       float64   `json:"cost_usd"`
	LimitHits     int64     `json:"limit_hits"`
	// CacheReadTokens are read again from the prompt cache on every model call, where a long
	// session's spend hides. Claude reports them apart from Tokens; Codex counts them inside its
	// input tokens too, so for Codex jobs they overlap Tokens.
	CacheReadTokens int64 `json:"cache_read_tokens"`
	// Lead is how often Lead's spec needed a correction in the window (N20).
	Lead LeadStats `json:"lead"`
	// CI is how long CI takes per repository and which signals the judge raised (CH2).
	CI CIHealth `json:"ci"`
}

// Count reads the counters of the window from since.
func Count(ctx context.Context, pool *pgxpool.Pool, tenant string, since time.Time) (Counters, error) {
	r, err := bookdb.New(pool).UsageSince(ctx, bookdb.UsageSinceParams{Tenant: tenant, Since: pgtype.Timestamptz{Time: since, Valid: true}})
	if err != nil {
		return Counters{}, fmt.Errorf("summary: counters: %w", err)
	}
	lead, err := BuildLead(ctx, pool, tenant, since)
	if err != nil {
		return Counters{}, err
	}
	ci, err := BuildCI(ctx, pool, tenant, since, time.Now())
	if err != nil {
		return Counters{}, err
	}
	return Counters{
		Lead: lead, CI: ci, Since: since, TasksCreated: r.TasksCreated, TasksFinished: r.TasksFinished,
		Jobs: r.Jobs, Tokens: r.Tokens, CostUSD: r.CostUsd, LimitHits: r.LimitHits, CacheReadTokens: r.CacheReadTokens,
	}, nil
}

// TaskLine is one task as the door's `recent` tool and a timeline's head show it. PR is the pull
// request number on the tenant's code host, 0 before one is opened.
type TaskLine struct {
	ID      int64     `json:"id"`
	Title   string    `json:"title"`
	State   string    `json:"state"`
	Repo    string    `json:"repo"`
	PR      int       `json:"pr,omitempty"`
	Updated time.Time `json:"updated"`
	// Waits names the environment the task's merged revision waits before for a person's Promote.
	// A released task with it is merged, not deployed there yet (live round E7, 2026-12-04).
	Waits string `json:"waits,omitempty"`
}

// PromotionWaits maps each task of the tenant that waits for a Promote to the environment.
func PromotionWaits(ctx context.Context, pool *pgxpool.Pool, tenant string) (map[int64]string, error) {
	rows, err := bookdb.New(pool).TaskPromotionWaits(ctx, tenant)
	if err != nil {
		return nil, fmt.Errorf("summary: promotion waits: %w", err)
	}
	out := make(map[int64]string, len(rows))
	for _, r := range rows {
		out[r.TaskID] = r.Environment
	}
	return out, nil
}

// maxRecent bounds the recent list, so one call never returns a tenant's whole history.
const maxRecent = 50

// Recent lists the tenant's tasks that changed since a time, newest first, finished ones
// included: what was merged, released, canceled or escalated.
func Recent(ctx context.Context, pool *pgxpool.Pool, tenant string, since time.Time) ([]TaskLine, error) {
	rows, err := bookdb.New(pool).ListRecentTasks(ctx, bookdb.ListRecentTasksParams{
		Tenant: tenant, Since: pgtype.Timestamptz{Time: since, Valid: true}, MaxRows: maxRecent,
	})
	if err != nil {
		return nil, fmt.Errorf("summary: recent: %w", err)
	}
	waits, err := PromotionWaits(ctx, pool, tenant)
	if err != nil {
		return nil, err
	}
	out := make([]TaskLine, 0, len(rows))
	for _, r := range rows {
		out = append(out, TaskLine{ID: r.ID, Title: r.Title, State: r.State, Repo: r.Repo, PR: int(r.PrNumber.Int32), Updated: r.UpdatedAt.Time, Waits: waits[r.ID]})
	}
	return out, nil
}

// TaskOf is one task's line, for the head of its timeline.
func TaskOf(ctx context.Context, pool *pgxpool.Pool, tenant string, id int64) (TaskLine, error) {
	t, err := bookdb.New(pool).GetTask(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && t.Tenant != tenant) {
		return TaskLine{}, fmt.Errorf("summary: task #%d: %w", id, ErrNoTask)
	}
	if err != nil {
		return TaskLine{}, fmt.Errorf("summary: task #%d: %w", id, err)
	}
	waits, err := PromotionWaits(ctx, pool, tenant)
	if err != nil {
		return TaskLine{}, err
	}
	return TaskLine{ID: t.ID, Title: t.Title, State: t.State, Repo: t.Repo, PR: int(t.PrNumber.Int32), Updated: t.UpdatedAt.Time, Waits: waits[t.ID]}, nil
}
