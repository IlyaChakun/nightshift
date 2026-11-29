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

// unescape undoes chatapi.Escape, which the card text went through for the chat.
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
}

// Count reads the counters of the window from since.
func Count(ctx context.Context, pool *pgxpool.Pool, tenant string, since time.Time) (Counters, error) {
	r, err := bookdb.New(pool).UsageSince(ctx, bookdb.UsageSinceParams{Tenant: tenant, Since: pgtype.Timestamptz{Time: since, Valid: true}})
	if err != nil {
		return Counters{}, fmt.Errorf("summary: counters: %w", err)
	}
	return Counters{
		Since: since, TasksCreated: r.TasksCreated, TasksFinished: r.TasksFinished,
		Jobs: r.Jobs, Tokens: r.Tokens, CostUSD: r.CostUsd, LimitHits: r.LimitHits,
	}, nil
}
