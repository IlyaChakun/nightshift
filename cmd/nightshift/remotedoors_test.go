package main

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/customization/config"
)

func doorTenant(name, listen string) config.Tenant {
	t := config.Tenant{Name: name}
	t.MCP.Remote.Listen = listen
	return t
}

func TestPlanRemoteDoors(t *testing.T) {
	t.Parallel()
	instTok, tokA, tokB := strings.Repeat("i", 40), strings.Repeat("a", 40), strings.Repeat("b", 40)

	t.Run("one tenant may use the instance token", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "mcp_token", instTok, 0o600)
		got, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "127.0.0.1:8765"), "off": {Name: "off"}}, config.Secrets{Dir: dir})
		if err != nil || len(got) != 1 || len(got[0].tenants) != 1 || got[0].tokens[0] != instTok {
			t.Fatalf("got %+v, %v", got, err)
		}
	})

	t.Run("two tenants share an address with their own tokens", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "mcp_token", instTok, 0o600)
		writeSecret(t, dir, "tenants/a/mcp_token", tokA, 0o600)
		writeSecret(t, dir, "tenants/b/mcp_token", tokB, 0o600)
		got, err := planRemoteDoors(map[string]config.Tenant{"b": doorTenant("b", "127.0.0.1:8765"), "a": doorTenant("a", "127.0.0.1:8765")}, config.Secrets{Dir: dir})
		if err != nil || len(got) != 1 || got[0].addr != "127.0.0.1:8765" {
			t.Fatalf("got %+v, %v", got, err)
		}
		if got[0].tenants[0].Name != "a" || got[0].tokens[0] != tokA || got[0].tenants[1].Name != "b" || got[0].tokens[1] != tokB {
			t.Fatalf("tenants and tokens do not match: %+v", got[0])
		}
	})

	// T6: with two tenants the instance token serves neither, so one connector never reaches both.
	t.Run("two tenants never fall back to the instance token", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "mcp_token", instTok, 0o600)
		writeSecret(t, dir, "tenants/a/mcp_token", tokA, 0o600)
		_, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "127.0.0.1:8765"), "b": doorTenant("b", "127.0.0.1:8766")}, config.Secrets{Dir: dir})
		if err == nil || !strings.Contains(err.Error(), "tenants/b/mcp_token") {
			t.Fatalf("err = %v, want a missing tenants/b/mcp_token", err)
		}
	})

	t.Run("a public address is refused", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "mcp_token", instTok, 0o600)
		if _, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "0.0.0.0:8765")}, config.Secrets{Dir: dir}); err == nil {
			t.Fatal("0.0.0.0 was accepted")
		}
	})

	t.Run("no tenant opens the door", func(t *testing.T) {
		t.Parallel()
		got, err := planRemoteDoors(map[string]config.Tenant{"a": {Name: "a"}}, config.Secrets{Dir: t.TempDir()})
		if err != nil || len(got) != 0 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
}
