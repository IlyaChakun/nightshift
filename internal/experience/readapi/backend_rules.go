package readapi

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/assurance/standards"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/experience/mcpdoor/toolset"
)

const ruleDays = 30

// Rules lists the active standards cards by stack with the findings of each rule in 30 days.
func (b *Book) Rules(ctx context.Context) (Rules, error) {
	cards, err := standards.List(b.Standards, nil)
	if err != nil {
		return Rules{}, fmt.Errorf("readapi: rules: %w", err)
	}
	rows, err := bookdb.New(b.Pool).FindingsByRule(ctx, bookdb.FindingsByRuleParams{
		Tenants: slices.Sorted(maps.Keys(b.Config)), Since: pgtype.Timestamptz{Time: time.Now().AddDate(0, 0, -ruleDays), Valid: true},
	})
	if err != nil {
		return Rules{}, fmt.Errorf("readapi: rules: %w", err)
	}
	counts := map[string]int64{}
	for _, r := range rows {
		counts[r.RuleID] = r.Findings
	}
	out := Rules{Days: ruleDays, Stacks: []RuleStack{}, Other: []RuleCount{}}
	byStack := map[string][]RuleCard{}
	for _, c := range cards {
		if c.Status != "active" {
			continue
		}
		byStack[c.Stack] = append(byStack[c.Stack], RuleCard{ID: c.ID, Title: c.Title, Enforcement: c.Enforcement, Severity: c.Severity, Findings: counts[c.ID]})
		delete(counts, c.ID)
	}
	for _, stack := range slices.Sorted(maps.Keys(byStack)) {
		out.Stacks = append(out.Stacks, RuleStack{Stack: stack, Cards: byStack[stack]})
	}
	for _, r := range rows {
		if n, ok := counts[r.RuleID]; ok {
			out.Other = append(out.Other, RuleCount{Rule: b.Mask.String(r.RuleID), Findings: n})
		}
	}
	return out, nil
}

// Tools lists the door's tools with the tenants that switched each off, and what each role reaches.
func (b *Book) Tools(_ context.Context) (Tools, error) {
	out := Tools{Tools: []Tool{}, Roles: []RoleReach{}}
	for _, name := range toolset.All() {
		t := Tool{Name: name, Kind: "decision", Off: []string{}}
		if toolset.Reads(name) {
			t.Kind = "read"
		}
		for _, tenant := range slices.Sorted(maps.Keys(b.Config)) {
			if slices.Contains(b.Config[tenant].MCP.ToolsOff, name) {
				t.Off = append(t.Off, tenant)
			}
		}
		out.Tools = append(out.Tools, t)
	}
	roles, err := config.LoadRoles(b.Roles)
	if err != nil {
		return Tools{}, fmt.Errorf("readapi: tools: %w", err)
	}
	for _, name := range slices.Sorted(maps.Keys(roles)) {
		repo := "worktree"
		if roles[name].ReadOnly() {
			repo = "read only"
		}
		out.Roles = append(out.Roles, RoleReach{Name: name, Repository: repo, Skills: nonNil(roles[name].Skills)})
	}
	return out, nil
}
