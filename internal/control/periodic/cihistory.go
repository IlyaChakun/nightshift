package periodic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

// CI history reads (design section 27, "CI health"; ADR 0032). Code collects the numbers and
// no model is involved.
const (
	// ciEvery is how often a tenant's repositories are read.
	ciEvery = time.Hour
	// ciRetry is when a failed read is tried again.
	ciRetry = 10 * time.Minute
	// ciFirstRuns is how many runs a repository's first read takes, so a new tenant starts with
	// history.
	ciFirstRuns = 100
	// ciMoreRuns caps the runs one read takes after the first, which bounds the calls to the code
	// host; a longer backlog drains over the next reads, oldest first.
	ciMoreRuns = 30
	// ciListRuns bounds the runs listed in one read.
	ciListRuns = 500
	// ciLookback is how far before the newest stored run the list reaches, so a run that was
	// still going at the previous read is found. A rerun of a run older than this is not seen.
	ciLookback = 24 * time.Hour
	// ciKeep is how long job rows are kept.
	ciKeep = 90 * 24 * time.Hour
	// ciSignalOnce is how long a recorded signal is not recorded again.
	ciSignalOnce = 14 * 24 * time.Hour
	// ciMaxError bounds a stored error text.
	ciMaxError = 300
)

// CIHistory stores the job history of each tenant repository's workflow runs in the book, once
// an hour, and drops rows older than 90 days. A repository it cannot read is logged and marked
// in the book as unread, never as one without runs. Run reads in the background so a slow code
// host does not hold the conductor; Collect is the same work, waited for.
type CIHistory struct {
	Pool   *pgxpool.Pool
	Source codehost.CIHistory
	Now    func() time.Time
	Log    *slog.Logger

	mu       sync.Mutex
	last     map[string]time.Time
	inflight map[string]bool
}

// Run starts the tenant's read when it is due and none is running.
func (h *CIHistory) Run(ctx context.Context, t config.Tenant) error {
	if h.Source == nil {
		return nil
	}
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.last == nil {
		h.last, h.inflight = map[string]time.Time{}, map[string]bool{}
	}
	if h.inflight[t.Name] {
		return nil
	}
	if at, ok := h.last[t.Name]; ok && now.Sub(at) < ciEvery {
		return nil
	}
	h.last[t.Name], h.inflight[t.Name] = now, true
	go func() {
		defer func() {
			h.mu.Lock()
			h.inflight[t.Name] = false
			h.mu.Unlock()
		}()
		if err := h.Collect(ctx, t); err != nil && ctx.Err() == nil {
			h.log().ErrorContext(ctx, "ci history not read", "tenant", t.Name, "error", err)
			// A failed read is tried again in ten minutes, not in an hour.
			h.mu.Lock()
			h.last[t.Name] = h.now().Add(ciRetry - ciEvery)
			h.mu.Unlock()
		}
	}()
	return nil
}

// Collect reads every repository of the tenant and prunes old rows. A repository that fails
// does not stop the others.
func (h *CIHistory) Collect(ctx context.Context, t config.Tenant) error {
	q := bookdb.New(h.Pool)
	now := h.now()
	var errs error
	for _, r := range t.Repos {
		repo := config.RepoName(r)
		if err := h.collectRepo(ctx, q, t.Name, repo, now); err != nil {
			errs = errors.Join(errs, fmt.Errorf("%s: %w", repo, err))
			text := []rune(err.Error())
			if len(text) > ciMaxError {
				text = text[:ciMaxError]
			}
			if serr := q.CISourceFailed(ctx, bookdb.CISourceFailedParams{Tenant: t.Name, Repo: repo, LastError: string(text)}); serr != nil {
				errs = errors.Join(errs, serr)
			}
			continue
		}
		if err := q.CISourceOK(ctx, bookdb.CISourceOKParams{Tenant: t.Name, Repo: repo}); err != nil {
			errs = errors.Join(errs, err)
		}
	}
	before := pgtype.Timestamptz{Time: now.Add(-ciKeep), Valid: true}
	if _, err := q.CIPruneJobs(ctx, bookdb.CIPruneJobsParams{Tenant: t.Name, Before: before}); err != nil {
		errs = errors.Join(errs, err)
	}
	if _, err := q.CIPruneRuns(ctx, bookdb.CIPruneRunsParams{Tenant: t.Name, Before: before}); err != nil {
		errs = errors.Join(errs, err)
	}
	if err := h.recordSignals(ctx, q, t.Name, now); err != nil {
		errs = errors.Join(errs, err)
	}
	return errs
}

// recordSignals writes each signal the judge raises as a book event, once in ciSignalOnce: the
// digest names a new one, and nothing opens a task from it (CH2, shadow period).
func (h *CIHistory) recordSignals(ctx context.Context, q *bookdb.Queries, tenant string, now time.Time) error {
	ci, err := summary.BuildCI(ctx, h.Pool, tenant, now.Add(-ciSignalOnce), now)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, s := range ci.New {
		have[s.Key] = true
	}
	var errs error
	for _, s := range ci.Signals {
		if have[s.Key] {
			continue
		}
		payload, err := json.Marshal(s)
		if err != nil {
			errs = errors.Join(errs, err)
			continue
		}
		if _, err := q.AppendEvent(ctx, bookdb.AppendEventParams{Tenant: tenant, Kind: summary.CISignalEvent, Actor: "system", Payload: payload}); err != nil {
			errs = errors.Join(errs, err)
			continue
		}
		h.log().InfoContext(ctx, "ci signal recorded", "tenant", tenant, "signal", s.Key)
	}
	return errs
}

func (h *CIHistory) collectRepo(ctx context.Context, q *bookdb.Queries, tenant, repo string, now time.Time) error {
	newest, err := q.CINewestRun(ctx, bookdb.CINewestRunParams{Tenant: tenant, Repo: repo})
	if err != nil {
		return err
	}
	var since time.Time
	limit, listed := ciMoreRuns, ciListRuns
	if newest.Runs == 0 {
		limit, listed = ciFirstRuns, ciFirstRuns
		// Nothing older than the retention is read: it would be pruned and read again every hour.
		since = now.Add(-ciKeep)
	} else {
		since = newest.Newest.Time.Add(-ciLookback)
	}
	runs, err := h.Source.CompletedRuns(ctx, repo, since, listed)
	if err != nil {
		return err
	}
	known := map[int64]int32{}
	if newest.Runs > 0 {
		rows, err := q.CIRunsRead(ctx, bookdb.CIRunsReadParams{Tenant: tenant, Repo: repo, Since: pgtype.Timestamptz{Time: since, Valid: true}})
		if err != nil {
			return err
		}
		for _, r := range rows {
			known[r.RunID] = r.RunAttempt
		}
	}
	// Oldest first: a read that stops early leaves only newer runs, which the next list still
	// reaches through the look-back.
	slices.SortFunc(runs, func(a, b codehost.WorkflowRun) int { return a.CreatedAt.Compare(b.CreatedAt) })
	read := 0
	var errs error
	for _, run := range runs {
		if at, ok := known[run.ID]; ok && int(at) >= run.Attempt {
			continue
		}
		if read == limit {
			break
		}
		read++
		// One run the code host will not give does not hold back the newer ones; it is tried
		// again at the next read and the error marks the repository.
		if err := h.storeRun(ctx, q, tenant, repo, run); err != nil {
			errs = errors.Join(errs, fmt.Errorf("run %d: %w", run.ID, err))
		}
	}
	return errs
}

// storeRun stores the jobs of a run and then marks the run read, so an interrupted read repeats
// the run and the unique keys of the job rows keep it from doubling.
func (h *CIHistory) storeRun(ctx context.Context, q *bookdb.Queries, tenant, repo string, run codehost.WorkflowRun) error {
	jobs, err := h.Source.RunJobs(ctx, repo, run.ID)
	if err != nil {
		return err
	}
	created := pgtype.Timestamptz{Time: run.CreatedAt, Valid: true}
	for _, j := range jobs {
		if _, err := q.CIInsertJob(ctx, bookdb.CIInsertJobParams{
			Tenant: tenant, Repo: repo, RunID: run.ID, RunAttempt: int32(j.Attempt), JobID: j.ID, //nolint:gosec // G115: an attempt is a small count
			Workflow: run.Workflow, Job: j.Name, Event: run.Event, OnDefault: run.OnDefault, HeadSha: run.HeadSHA, Conclusion: j.Conclusion,
			StartedAt:    pgtype.Timestamptz{Time: j.StartedAt, Valid: true},
			CompletedAt:  pgtype.Timestamptz{Time: j.CompletedAt, Valid: true},
			RunCreatedAt: created,
		}); err != nil {
			return err
		}
	}
	return q.CIMarkRunRead(ctx, bookdb.CIMarkRunReadParams{Tenant: tenant, Repo: repo, RunID: run.ID, RunAttempt: int32(run.Attempt), RunCreatedAt: created}) //nolint:gosec // G115: an attempt is a small count
}

func (h *CIHistory) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h *CIHistory) log() *slog.Logger {
	if h.Log != nil {
		return h.Log
	}
	return slog.Default()
}
