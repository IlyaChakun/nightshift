package dispatch

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// eventPRClosedOnCancel marks a canceled task whose pull request the conductor has dealt with:
// closed it, or found it already closed or merged.
const eventPRClosedOnCancel = "pr.closed_on_cancel"

// cancelPRWindow bounds how far back a sweep looks for canceled tasks, so a new instance does
// not close pull requests of tasks canceled long ago that a person may have taken over.
const cancelPRWindow = 7 * 24 * time.Hour

// CloseCanceledPRs closes the open pull request of every recently canceled task of the tenant
// with a comment that says why (market-brain, 2026-12-04: a canceled task left its pull request
// open). It deletes nothing: the branch stays, and a person can reopen the pull request. A pull
// request the code host cannot read now is tried again on the next sweep.
func (c *Conductor) CloseCanceledPRs(ctx context.Context, t config.Tenant) error {
	if c.Forge == nil {
		return nil
	}
	q := bookdb.New(c.Pool)
	tasks, err := q.ListCanceledTasksWithPR(ctx, bookdb.ListCanceledTasksWithPRParams{
		Tenant: t.Name, Since: pgtype.Timestamptz{Time: c.now().Add(-cancelPRWindow), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("conductor: canceled tasks with a pull request: %w", err)
	}
	var errs []error
	for _, task := range tasks {
		if err := c.closeCanceledPR(ctx, task); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (c *Conductor) closeCanceledPR(ctx context.Context, task bookdb.BookTask) error {
	ref := codehost.PRRef{Repo: task.Repo, Number: prNumber(task), HeadSHA: task.HeadSha.String}
	st, err := c.Forge.PRState(ctx, ref)
	if err != nil {
		return fmt.Errorf("conductor: pull request of canceled task %d: %w", task.ID, err)
	}
	note := "the pull request was already " + st.State
	if st.State == "open" {
		comment := fmt.Sprintf("Task #%d was canceled in Nightshift, so this pull request is closed. The branch stays: reopen the pull request to keep the work.", task.ID)
		if err := c.Forge.ClosePR(ctx, ref, comment); err != nil {
			return fmt.Errorf("conductor: close pull request of canceled task %d: %w", task.ID, err)
		}
		note = "closed the pull request"
	}
	return recordEvent(ctx, bookdb.New(c.Pool), task, eventPRClosedOnCancel, note)
}
