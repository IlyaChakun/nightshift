package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

// Promotion actions on the card of a revision that waits before an environment (plan item E3b).
const (
	ActionPromote = "promote"
	ActionHold    = "hold"
)

// PromoteMerge releases the merge commit of a task along the tenant's environments (design
// section 17, "Environments and promotion"). Where the way stops for a person it posts the card;
// the bool is false when the repository has no stage at all.
func (c *Conductor) PromoteMerge(ctx context.Context, t config.Tenant, repo string, taskID int64, mergeSHA string) (deploy.ReleaseResult, bool, error) {
	if c.Stages == nil {
		return deploy.ReleaseResult{}, false, nil
	}
	stages, err := c.Stages(ctx, repo)
	if err != nil || len(stages) == 0 {
		return deploy.ReleaseResult{}, false, err
	}
	job := deploy.Job{Tenant: t.Name, TaskID: taskID, Rev: deployapi.Revision(mergeSHA)}
	res, err := deploy.Promote(ctx, job, stages)
	if err != nil {
		return deploy.ReleaseResult{}, false, err
	}
	if err := c.promoted(ctx, t, repo, job, stages, res, nil); err != nil {
		// The release itself is done and journaled; only the card is missing. The train must not
		// count a revision that runs as a failed release (review of #641).
		c.log().ErrorContext(ctx, "promotion card not recorded", "tenant", t.Name, "task", taskID, "waiting", res.Waiting, "error", err)
	}
	return res.First, res.Ran, nil
}

// RunPromotions releases the revisions a person promoted, oldest first, and goes on along the
// environments after them. A promotion that fails a step stays and runs again on the next pass.
func (c *Conductor) RunPromotions(ctx context.Context, t config.Tenant) error {
	if c == nil || c.Stages == nil {
		return nil
	}
	q := bookdb.New(c.Pool)
	rows, err := q.PromotionsToRun(ctx, t.Name)
	if err != nil {
		return fmt.Errorf("conductor: promotions: %w", err)
	}
	var errs error
	for _, p := range rows {
		// One promotion that cannot run must not hold the tenant's others: it stays and runs again
		// on the next pass (review of #641).
		if err := c.runPromotion(ctx, t, q, p); err != nil {
			errs = errors.Join(errs, fmt.Errorf("promotion %d: %w", p.ID, err))
		}
	}
	return errs
}

// runPromotion releases one promoted revision from its environment on and finishes the row.
func (c *Conductor) runPromotion(ctx context.Context, t config.Tenant, q *bookdb.Queries, p bookdb.PromotionsToRunRow) error {
	stages, err := c.Stages(ctx, p.Repo)
	if err != nil {
		return err
	}
	job := deploy.Job{Tenant: t.Name, TaskID: p.TaskID, Rev: deployapi.Revision(p.Revision)}
	from := slices.IndexFunc(stages, func(s deploy.Stage) bool { return s.Name == p.Environment })
	var res deploy.PromoteResult
	if from < 0 || stages[from].Runner == nil {
		// The environment left tenant.yaml or lost its target since the card: nothing to deploy.
		res.Failed, res.Detail = p.Environment, "the environment has no deploy target any more"
	} else if res, err = deploy.PromoteFrom(ctx, job, stages, from, p.Decision.String); err != nil {
		return c.platformFailed(ctx, t, q, p, err)
	}
	if err := c.promoted(ctx, t, p.Repo, job, stages, res, &p); err != nil {
		return err
	}
	if err := q.FinishPromotion(ctx, p.ID); err != nil {
		return fmt.Errorf("conductor: finish promotion %d: %w", p.ID, err)
	}
	return nil
}

// platformFailed counts a promoted release that could not finish on the platform. After
// platformAttempts the promotion stops and Lead gets a task with the log; until then it runs again
// on the next pass.
func (c *Conductor) platformFailed(ctx context.Context, t config.Tenant, q *bookdb.Queries, p bookdb.PromotionsToRunRow, cause error) error {
	n, err := q.PromotionAttempt(ctx, p.ID)
	if err != nil {
		return errors.Join(cause, fmt.Errorf("conductor: count attempt: %w", err))
	}
	if n < platformAttempts {
		return cause
	}
	f := deployFailure{Env: p.Environment, Revision: p.Revision, Kind: failurePlatform, Log: cause.Error(), TaskID: p.TaskID}
	return errors.Join(cause, c.openDeployFailure(ctx, t.Name, p.Repo, f))
}

// promoted tells the task's thread how far the revision went after a person's promotion (done is
// that promotion), and posts the card where the way stops for a person.
func (c *Conductor) promoted(ctx context.Context, t config.Tenant, repo string, job deploy.Job, stages []deploy.Stage, res deploy.PromoteResult, done *bookdb.PromotionsToRunRow) error {
	if res.Failed != "" {
		c.log().WarnContext(ctx, "promotion failed", "tenant", job.Tenant, "task", job.TaskID, "revision", job.Rev,
			"released", res.Released, "failed", res.Failed, "detail", res.Detail)
	}
	if res.Failed != "" && res.Outcome != "" {
		// A revision that failed its smoke after it took an environment: a task with the log.
		f := deployFailure{Env: res.Failed, Revision: string(job.Rev), Kind: failureSmoke, Log: res.Detail, TaskID: job.TaskID, Outcome: res.Outcome}
		if err := c.openDeployFailure(ctx, t.Name, repo, f); err != nil {
			return err
		}
	}
	q := bookdb.New(c.Pool)
	task, err := q.GetTask(ctx, job.TaskID)
	if err != nil {
		return fmt.Errorf("conductor: promotion task: %w", err)
	}
	if ref, ok := threadOf(task); done != nil && ok && c.Outbox != nil {
		text := promotedText(done.Environment, res, chatapi.WantsRussian(t.Language.Chat, task.Title))
		if err := c.postCard(ctx, q, task, chatapi.CardBlocker, text, nil, ref, "promotion-done:"+strconv.FormatInt(done.ID, 10)); err != nil {
			return err
		}
	}
	if res.Waiting == "" {
		return nil
	}
	return c.askPromotion(ctx, t, job, stages, res, done)
}

// askPromotion records that the revision waits before res.Waiting, supersedes the older cards of
// the repository there, and posts the card in the task's thread.
func (c *Conductor) askPromotion(ctx context.Context, t config.Tenant, job deploy.Job, stages []deploy.Stage, res deploy.PromoteResult, done *bookdb.PromotionsToRunRow) error {
	auto := slices.ContainsFunc(stages, func(s deploy.Stage) bool { return s.Name == res.Waiting && s.Auto })
	return pgx.BeginFunc(ctx, c.Pool, func(tx pgx.Tx) error {
		q := bookdb.New(tx)
		earlier, err := q.SupersedePromotions(ctx, bookdb.SupersedePromotionsParams{TaskID: job.TaskID, Tenant: job.Tenant, Environment: res.Waiting, Revision: string(job.Rev)})
		if err != nil {
			return fmt.Errorf("conductor: supersede promotions: %w", err)
		}
		includes := []int64{} // a nil slice is NULL in the book
		if done != nil {
			// The promoted revision still carries the tasks its own card named (review of #641).
			includes = append(includes, done.Includes...)
		}
		for _, e := range earlier {
			includes = append(includes, e.Includes...)
			includes = append(includes, e.TaskID)
		}
		slices.Sort(includes)
		includes = slices.Compact(slices.DeleteFunc(includes, func(id int64) bool { return id == job.TaskID }))
		released := []string{} // a nil slice is NULL in the book
		if done != nil {
			released = append(released, done.Released...)
		}
		released = append(released, res.Released...)
		p, err := q.AddPromotion(ctx, bookdb.AddPromotionParams{
			Tenant: job.Tenant, Environment: res.Waiting, TaskID: job.TaskID, Revision: string(job.Rev),
			Includes: includes, Released: released,
		})
		if err != nil {
			return fmt.Errorf("conductor: add promotion: %w", err)
		}
		task, err := q.GetTask(ctx, job.TaskID)
		if err != nil {
			return fmt.Errorf("conductor: promotion task: %w", err)
		}
		ref, ok := threadOf(task)
		if c.Outbox == nil {
			return nil // the row waits for a click from a door that reads it; nothing to post
		}
		if !ok {
			c.log().WarnContext(ctx, "promotion waits, but the task has no chat thread for its card", "task", job.TaskID, "environment", res.Waiting)
			return nil
		}
		titles, err := taskTitles(ctx, q, p.Includes)
		if err != nil {
			return err
		}
		card := promotionCard(task, p, titles, auto, chatapi.WantsRussian(t.Language.Chat, task.Title))
		card.Thread = ref
		return c.enqueueCard(ctx, q, task, card, "promotion:"+strconv.FormatInt(p.ID, 10))
	})
}

// threadOf is the task's chat thread, if it has one.
func threadOf(task bookdb.BookTask) (chatapi.MessageRef, bool) {
	ref, err := ThreadOf(task)
	return ref, err == nil
}

// enqueueCard sends a card to the task's thread through the outbox, once per key.
func (c *Conductor) enqueueCard(ctx context.Context, q *bookdb.Queries, task bookdb.BookTask, card chatapi.Card, key string) error {
	body, err := json.Marshal(card)
	if err != nil {
		return fmt.Errorf("conductor: card: %w", err)
	}
	return c.Outbox.Enqueue(ctx, q, task.Tenant, task.ID, outbox.ChatTarget, key, body)
}

// taskTitles names the earlier tasks a revision carries, newest first, at most ten.
func taskTitles(ctx context.Context, q *bookdb.Queries, ids []int64) ([]string, error) {
	var out []string
	for i := len(ids) - 1; i >= 0 && len(out) < 10; i-- {
		task, err := q.GetTask(ctx, ids[i])
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("conductor: promotion task %d: %w", ids[i], err)
		}
		out = append(out, fmt.Sprintf("#%d %s", task.ID, chatapi.Escape(task.Title)))
	}
	return out, nil
}

// promotionCard asks a person to Promote or Hold one revision before one environment: what it
// carries, where it runs and passed smoke, and why it waits. Its version is the promotion's id,
// so a click is bound to this revision and this environment.
func promotionCard(task bookdb.BookTask, p bookdb.BookPromotion, earlier []string, auto, ru bool) chatapi.Card {
	short := p.Revision[:min(7, len(p.Revision))]
	tasks := fmt.Sprintf("#%d %s", task.ID, chatapi.Escape(task.Title))
	if len(earlier) > 0 {
		tasks += ", " + strings.Join(earlier, ", ")
	}
	var b strings.Builder
	if ru {
		fmt.Fprintf(&b, "*Ревизия %s ждёт решения перед окружением %s.*\nЗадачи в ней: %s\n", short, p.Environment, tasks)
		if len(p.Released) > 0 {
			fmt.Fprintf(&b, "Работает и прошла smoke: %s.\n", strings.Join(p.Released, ", "))
		}
		if auto {
			fmt.Fprintf(&b, "Почему ждёт: в %s ещё нет удачного деплоя (первый деплой или деплой после отката).", p.Environment)
		} else {
			fmt.Fprintf(&b, "Почему ждёт: %s продвигается только по кнопке человека.", p.Environment)
		}
	} else {
		fmt.Fprintf(&b, "*Revision %s waits for a decision before %s.*\nTasks in it: %s\n", short, p.Environment, tasks)
		if len(p.Released) > 0 {
			fmt.Fprintf(&b, "Live and smoke passed on: %s.\n", strings.Join(p.Released, ", "))
		}
		if auto {
			fmt.Fprintf(&b, "Why it waits: %s has no deployment that held yet (a first deploy, or one after a rollback).", p.Environment)
		} else {
			fmt.Fprintf(&b, "Why it waits: %s is promoted only by a person's button.", p.Environment)
		}
	}
	return chatapi.Card{
		Tenant: task.Tenant, TaskID: strconv.FormatInt(task.ID, 10), Version: int(p.ID),
		Kind: chatapi.CardDecisionNeeded, Text: b.String(),
		Buttons: []chatapi.Button{{Action: ActionPromote, Label: "Promote"}, {Action: ActionHold, Label: "Hold"}},
	}
}

// promotedText is the thread's note after a promotion ran.
func promotedText(env string, res deploy.PromoteResult, ru bool) string {
	if res.Failed != "" {
		d := chatapi.Escape(res.Detail)
		var en, rus string
		switch res.Outcome {
		case deploy.RolledBack:
			en, rus = "The deploy to %s failed and was rolled back: %s", "Деплой в %s не удался и откатан: %s"
		case deploy.RollbackImpossible:
			en, rus = "The deploy to %s failed and there is no earlier revision to return to, so it runs the failed one; a person decides: %s",
				"Деплой в %s не удался, а вернуться не к чему: там работает неудачная ревизия, решает человек: %s"
		default:
			en, rus = "Nothing was deployed to %s: %s", "В %s ничего не выкачено: %s"
		}
		if ru {
			return fmt.Sprintf(rus, res.Failed, d)
		}
		return fmt.Sprintf(en, res.Failed, d)
	}
	switch {
	case len(res.Released) == 0 && ru:
		return "Продвинуто в " + env + "."
	case len(res.Released) == 0:
		return "Promoted to " + env + "."
	case ru:
		return fmt.Sprintf("Продвинуто: работает и прошло smoke на %s.", strings.Join(res.Released, ", "))
	}
	return fmt.Sprintf("Promoted: live and smoke passed on %s.", strings.Join(res.Released, ", "))
}
