package config

import (
	"strings"
	"testing"
)

// TestARepositoryBelongsToOneTenant: two tenants naming one repository are refused, because
// their parallel loops would share and prune one mirror (T1).
func TestARepositoryBelongsToOneTenant(t *testing.T) {
	t.Parallel()
	inst := Instance{Name: "personal", Tenants: map[string]Tenant{
		"example-solo": {Name: "example-solo", Repos: []string{"github.com/example-owner/example-solo"}},
		"example-team": {Name: "example-team", Repos: []string{"github.com/example-org/example-team", "github.com/example-owner/example-solo"}},
	}}
	err := inst.check()
	if err == nil || !strings.Contains(err.Error(), "tenant example-team: repository github.com/example-owner/example-solo already belongs to tenant example-solo") {
		t.Fatalf("got %v", err)
	}
	// Another host or another case still names the same mirror.
	inst.Tenants["example-team"] = Tenant{Name: "example-team", Repos: []string{"git.example.com/Example-Owner/example-solo"}}
	if err := inst.check(); err == nil {
		t.Fatal("the same owner/name on another host and in another case was accepted")
	}
	inst.Tenants["example-team"] = Tenant{Name: "example-team", Repos: []string{"github.com/example-org/example-team"}}
	if err := inst.check(); err != nil {
		t.Fatalf("distinct repositories refused: %v", err)
	}
}

// TestAWorkInstanceRefusesPersonalPlans: company code never runs on a personal subscription or
// ChatGPT login (design section 12); the config enforces what the docs promise (T1).
func TestAWorkInstanceRefusesPersonalPlans(t *testing.T) {
	t.Parallel()
	for _, auth := range []string{"subscription", "chatgpt"} {
		inst := Instance{Name: "work", TrustDomain: "work", Providers: map[string]Provider{"p": {Harness: "claude", Auth: auth}}}
		if err := inst.check(); err == nil || !strings.Contains(err.Error(), "personal plan") {
			t.Errorf("work instance with auth %s: %v", auth, err)
		}
		inst.TrustDomain = "personal"
		if err := inst.check(); err != nil {
			t.Errorf("personal instance with auth %s refused: %v", auth, err)
		}
	}
	for _, auth := range []string{"api_key", "org_api_key"} {
		inst := Instance{Name: "work", TrustDomain: "work", Providers: map[string]Provider{"p": {Harness: "claude", Auth: auth, KeyEnv: "ANTHROPIC_API_KEY"}}}
		if err := inst.check(); err != nil {
			t.Errorf("work instance with auth %s refused: %v", auth, err)
		}
	}
}

// TestClaudeReadsOnlyItsOwnKeyVariable: the claude adapter passes only ANTHROPIC_API_KEY, so a
// claude provider naming another key_env would run with no key at all (T1).
func TestClaudeReadsOnlyItsOwnKeyVariable(t *testing.T) {
	t.Parallel()
	inst := Instance{Name: "work", TrustDomain: "work", Providers: map[string]Provider{"p": {Harness: "claude", Auth: "org_api_key", KeyEnv: "ANTHROPIC_WORK_KEY"}}}
	if err := inst.check(); err == nil || !strings.Contains(err.Error(), "reads only ANTHROPIC_API_KEY") {
		t.Fatalf("got %v", err)
	}
}

// Review of #564: the key_env rule is about API keys; a subscription provider is not refused
// for naming its token variable.
func TestTheKeyEnvRuleSkipsTheSubscription(t *testing.T) {
	t.Parallel()
	inst := Instance{Name: "personal", TrustDomain: "personal", Providers: map[string]Provider{"p": {Harness: "claude", Auth: "subscription", KeyEnv: "CLAUDE_CODE_OAUTH_TOKEN"}}}
	if err := inst.check(); err != nil {
		t.Fatalf("got %v", err)
	}
}
