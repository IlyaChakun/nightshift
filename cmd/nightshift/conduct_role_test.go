package main

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/customization/config"
)

func TestARoleRunForNoRoleIsRefused(t *testing.T) {
	t.Parallel()
	roles := map[string]config.Role{"lead": {Name: "lead"}}
	ok := config.Tenant{Name: "example-solo", Roles: map[string]config.RoleRun{"lead": {Effort: "max"}}}
	if err := checkRoleRuns(map[string]config.Tenant{"example-solo": ok}, roles); err != nil {
		t.Fatal(err)
	}
	typo := config.Tenant{Name: "example-solo", Roles: map[string]config.RoleRun{"leed": {Effort: "max"}}}
	if err := checkRoleRuns(map[string]config.Tenant{"example-solo": typo}, roles); err == nil || !strings.Contains(err.Error(), "roles.leed") {
		t.Fatalf("a typo was accepted: %v", err)
	}
}

// Regression (retro 2026-12-19): a tenant on the inbox adapter got no morning digest, because
// only slack-app could message the owner without a task.
func TestTheDigestGoesToSlackAndInboxTenants(t *testing.T) {
	t.Parallel()
	for adapter, want := range map[string]bool{"slack-app": true, "inbox": true, "github-only": false, "": false} {
		tenant := config.Tenant{Name: "example-solo", Chat: config.Adapter{Adapter: adapter}}
		if got := canMessageOwner(tenant); got != want {
			t.Errorf("canMessageOwner(%q) = %v, want %v", adapter, got, want)
		}
		if got := canWelcome(tenant); got != (adapter == "slack-app") {
			t.Errorf("canWelcome(%q) = %v: the welcome text speaks of Slack", adapter, got)
		}
	}
}
