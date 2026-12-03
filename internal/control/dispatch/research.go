package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// needsResearchPrefix starts the blocked_reason of a Builder that stopped for a choice the spec
// does not cover (roles/builder.md).
const needsResearchPrefix = "needs_research:"

// maxResearchReturns is how often one task may go back to Lead; the next stop escalates to the
// owner, so Builder and Lead cannot loop.
const maxResearchReturns = 2

// maxAskRunes bounds the reason that reaches Lead's prompt.
const maxAskRunes = 500

// backToLead sends a task whose Builder stopped with needs_research back to Lead, with the
// reason in the thread. It reports false when that is not possible (the Lead stage is off, the
// reason is another one, the task has no owner words, or it already came back twice) and the
// caller escalates. The first task of a spec with several tasks goes back too: Lead answers
// with a spec for this task alone (checkPartSpec), so its queued siblings are not touched.
func (c *Conductor) backToLead(ctx context.Context, t config.Tenant, task bookdb.BookTask, job bookdb.BookJob, reason string) (bool, error) {
	if _, ok := c.Roles["lead"]; !ok || len(c.Router.Chains["lead"]) == 0 || c.Outbox == nil {
		return false, nil
	}
	ask, ok := strings.CutPrefix(strings.TrimSpace(reason), needsResearchPrefix)
	if !ok {
		return false, nil
	}
	q := bookdb.New(c.Pool)
	events, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
	if err != nil {
		return false, fmt.Errorf("conductor: %w", err)
	}
	n, hasOwner := 0, false
	for _, e := range events {
		switch e.Kind {
		case eventResearchRequested:
			if !ofJob(e, job.ID) { // a repeated consumption of this job is not another return
				n++
			}
		case "task_created", "owner_message":
			hasOwner = true
		}
	}
	// A sibling made from a spec has no owner words of its own for Lead to answer.
	if n >= maxResearchReturns || !hasOwner {
		return false, nil
	}
	// One line, so Builder's words cannot pose as another turn of the thread.
	ask = strings.Join(strings.Fields(ask), " ")
	if r := []rune(ask); len(r) > maxAskRunes {
		ask = string(r[:maxAskRunes])
	}
	payload, _ := json.Marshal(map[string]string{"text": "Builder stopped: " + ask}) //nolint:errchkjson // a string map always encodes
	if err := recordJobEvent(ctx, q, task, job.ID, eventResearchRequested, "builder", payload); err != nil {
		return false, err
	}
	if _, err := q.ConsumeJob(ctx, job.ID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("conductor: %w", err)
	}
	_, err = c.move(ctx, t, task, flow.ResearchNeeded, "")
	return err == nil, err
}

// ruleNoResearchRecord is the check that blocks a patch adding a dependency no ADR lists under
// "Considered Options" (internal/assurance/check/deps.go).
const ruleNoResearchRecord = "dependency.no-research-record"

// stopForResearch acts on a patch that adds a dependency without a research record as if Builder
// had stopped with needs_research: the task goes back to Lead with the findings, or escalates when
// it cannot. Builder never gets another round on it.
func (c *Conductor) stopForResearch(ctx context.Context, t config.Tenant, task bookdb.BookTask, job bookdb.BookJob, handoff json.RawMessage, found []bookdb.BookFindingState) error {
	// No kept work: the next Builder round must not start from a manifest that already holds the
	// package, whatever Lead's record decides (review of #590).
	c.dropKept(ctx, task)
	c.storeHandoff(ctx, task, job.ID, "builder", handoff)
	var deps []string
	for _, f := range found {
		if f.RuleID != ruleNoResearchRecord || f.Status != "open" {
			continue
		}
		// "the patch adds the dependency <name> and no ADR ..." names the package; the path says where.
		dep := f.Message
		if _, rest, ok := strings.Cut(dep, "adds the dependency "); ok {
			dep, _, _ = strings.Cut(rest, " ")
		}
		if f.Path.Valid {
			dep += " (" + f.Path.String + ")"
		}
		if !slices.Contains(deps, dep) {
			deps = append(deps, dep)
		}
	}
	// The instruction first: backToLead cuts the ask at maxAskRunes, and a long list must not cut it.
	ask := "write or update the ADR yourself, return it in `documents`, and name under \"Considered Options\" each package exactly as its manifest does; no ADR names these: " +
		strings.Join(deps, "; ")
	if back, err := c.backToLead(ctx, t, task, job, needsResearchPrefix+" "+ask); back || err != nil {
		return err
	}
	return c.escalate(ctx, t, task, job, flow.Escalate, "Builder added dependencies that no ADR lists by name ("+bounded(strings.Join(deps, "; "), 300)+
		"); revisit the spec so Lead records the choice, or cancel")
}
