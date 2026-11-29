package main

import (
	"net"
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
		got, _, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "127.0.0.1:8765"), "off": {Name: "off"}}, config.Secrets{Dir: dir})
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
		got, _, err := planRemoteDoors(map[string]config.Tenant{"b": doorTenant("b", "127.0.0.1:8765"), "a": doorTenant("a", "127.0.0.1:8765")}, config.Secrets{Dir: dir})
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
		got, skipped, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "127.0.0.1:8765"), "b": doorTenant("b", "127.0.0.1:8766")}, config.Secrets{Dir: dir})
		if err != nil || len(got) != 1 || got[0].tenants[0].Name != "a" {
			t.Fatalf("got %+v, %v; want only a's door", got, err)
		}
		if e := skipped["b"]; e == nil || !strings.Contains(e.Error(), "tenants/b/mcp_token") {
			t.Fatalf("skipped = %v, want b without its tenants/b/mcp_token", skipped)
		}
	})

	t.Run("a public address is refused", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "mcp_token", instTok, 0o600)
		if _, _, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "0.0.0.0:8765")}, config.Secrets{Dir: dir}); err == nil {
			t.Fatal("0.0.0.0 was accepted")
		}
	})

	t.Run("no tenant opens the door", func(t *testing.T) {
		t.Parallel()
		got, _, err := planRemoteDoors(map[string]config.Tenant{"a": {Name: "a"}}, config.Secrets{Dir: t.TempDir()})
		if err != nil || len(got) != 0 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})

}

// TestPlanRemoteDoorsKeepsTenantsApart holds the fixes of the review of #507 (T1 regressions).
func TestPlanRemoteDoorsKeepsTenantsApart(t *testing.T) {
	t.Parallel()
	instTok, tokA, tokB := strings.Repeat("i", 40), strings.Repeat("a", 40), strings.Repeat("b", 40)

	// A tenant file that cannot be read never yields to the instance token.
	t.Run("a bad tenant file does not fall back", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "mcp_token", instTok, 0o600)
		writeSecret(t, dir, "tenants/a/mcp_token", tokA, 0o644)
		got, skipped, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "127.0.0.1:8765")}, config.Secrets{Dir: dir})
		if err != nil || len(got) != 0 || skipped["a"] == nil {
			t.Fatalf("got %+v, skipped %v, err %v; want a's door shut", got, skipped, err)
		}
	})

	// One token in two tenants, even on two addresses, opens neither.
	t.Run("a token shared across addresses", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "tenants/a/mcp_token", tokA, 0o600)
		writeSecret(t, dir, "tenants/b/mcp_token", tokA, 0o600)
		got, skipped, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "127.0.0.1:8765"), "b": doorTenant("b", "127.0.0.1:8766")}, config.Secrets{Dir: dir})
		if err != nil || len(got) != 0 || skipped["a"] == nil || skipped["b"] == nil {
			t.Fatalf("got %+v, skipped %v, err %v; want both shut", got, skipped, err)
		}
	})

	// Two spellings of one port are one listener.
	t.Run("localhost and 127.0.0.1 are one listener", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "tenants/a/mcp_token", tokA, 0o600)
		writeSecret(t, dir, "tenants/b/mcp_token", tokB, 0o600)
		got, _, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "localhost:8765"), "b": doorTenant("b", "127.0.0.1:8765")}, config.Secrets{Dir: dir})
		if err != nil || len(got) != 1 || got[0].addr != "127.0.0.1:8765" || len(got[0].tenants) != 2 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})

	// A short token shuts its tenant's door, not the factory.
	t.Run("a short token keeps the door shut", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "tenants/a/mcp_token", tokA, 0o600)
		writeSecret(t, dir, "tenants/b/mcp_token", "changeme", 0o600)
		got, skipped, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "127.0.0.1:8765"), "b": doorTenant("b", "127.0.0.1:8765")}, config.Secrets{Dir: dir})
		if err != nil || len(got) != 1 || len(got[0].tenants) != 1 || got[0].tenants[0].Name != "a" || skipped["b"] == nil {
			t.Fatalf("got %+v, skipped %v, err %v", got, skipped, err)
		}
	})

	t.Run("a port with a leading zero is the same port", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeSecret(t, dir, "tenants/a/mcp_token", tokA, 0o600)
		writeSecret(t, dir, "tenants/b/mcp_token", tokB, 0o600)
		got, _, err := planRemoteDoors(map[string]config.Tenant{"a": doorTenant("a", "127.0.0.1:08765"), "b": doorTenant("b", "127.0.0.1:8765")}, config.Secrets{Dir: dir})
		if err != nil || len(got) != 1 || got[0].addr != "127.0.0.1:8765" {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
}

// TestDoorBindIP: the door binds only an address inside the tunnel's subnet, never another
// network's (review of #507, plan I6b).
func TestDoorBindIP(t *testing.T) {
	t.Parallel()
	addrs := []net.Addr{
		&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
		&net.IPNet{IP: net.ParseIP("172.18.0.3"), Mask: net.CIDRMask(16, 32)},
		&net.IPNet{IP: net.ParseIP("10.231.253.2"), Mask: net.CIDRMask(29, 32)},
	}
	ip, err := doorBindIP(addrs, "10.231.253.0/29")
	if err != nil || ip.String() != "10.231.253.2" {
		t.Fatalf("ip %v, err %v", ip, err)
	}
	if _, err := doorBindIP(addrs[:2], "10.231.253.0/29"); err == nil {
		t.Fatal("an address outside the subnet was taken")
	}
	if _, err := doorBindIP(addrs, "not-a-subnet"); err == nil {
		t.Fatal("a bad subnet was accepted")
	}
}
