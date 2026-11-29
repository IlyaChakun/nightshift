package deploy_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// tunnelService reads the keys the tunnel checks need beside the shared ones.
type tunnelService struct {
	service     `yaml:",inline"`
	NetworkMode string `yaml:"network_mode"`
	User        string `yaml:"user"`
}

// TestTunnelOnlyInItsProfile (T6): without the tunnel profile nothing reaches the remote door;
// with it, the ngrok agent reaches nightshift only on the internal door network, which no other
// service joins, publishes no port, is not root and holds only its own token, and no other service
// holds that token.
func TestTunnelOnlyInItsProfile(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Services map[string]tunnelService `yaml:"services"`
		Networks map[string]struct {
			Internal bool `yaml:"internal"`
		} `yaml:"networks"`
	}
	if err := yaml.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	tun, ok := c.Services["tunnel"]
	if !ok {
		t.Fatal("no tunnel service")
	}
	if !slices.Equal(tun.Profiles, []string{"tunnel"}) {
		t.Errorf("tunnel profiles = %v, want only tunnel", tun.Profiles)
	}
	if tun.NetworkMode != "" || !slices.Equal(tun.Networks, []string{"door", "internet"}) || len(tun.Ports) != 0 {
		t.Errorf("tunnel must sit on door and internet only and publish nothing: %q %v %v", tun.NetworkMode, tun.Networks, tun.Ports)
	}
	if !c.Networks["door"].Internal {
		t.Error("the door network must be internal")
	}
	if ns := c.Services["nightshift"]; !slices.Contains(ns.Command, "--remote-door-host") {
		t.Error("nightshift must bind the remote door on the door network")
	}
	if !strings.Contains(tun.Environment["NIGHTSHIFT_MCP_UPSTREAM"], "nightshift-door:") {
		t.Error("the tunnel must reach nightshift by its door alias, which resolves only on the door network")
	}
	if !tun.ReadOnly || !slices.Equal(tun.CapDrop, []string{"ALL"}) || tun.User == "" || tun.User == "0" {
		t.Error("tunnel must run read-only, without capabilities and not as root")
	}
	if len(tun.Secrets) != 1 || tun.Secrets[0].Source != "ngrok_authtoken" {
		t.Errorf("tunnel secrets = %v, want only ngrok_authtoken", tun.Secrets)
	}
	othersStayOut(t, c.Services)
}

// othersStayOut: no service but the tunnel holds its token or joins the door network beside
// nightshift, and none shares another's network namespace.
func othersStayOut(t *testing.T, services map[string]tunnelService) {
	t.Helper()
	for name, s := range services {
		if name != "tunnel" && holds(s.service, "ngrok_authtoken") {
			t.Errorf("%s holds ngrok_authtoken", name)
		}
		if s.NetworkMode != "" {
			t.Errorf("%s shares another service's network namespace", name)
		}
		if name != "tunnel" && name != "nightshift" && slices.Contains(s.Networks, "door") {
			t.Errorf("%s joins the door network", name)
		}
	}
}

// TestTunnelScriptKeepsTheTokenOffTheCommandLine: the authtoken goes to ngrok through its
// environment, read from the secret file, never as a flag that `ps` shows.
func TestTunnelScriptKeepsTheTokenOffTheCommandLine(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("tunnel/start.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if strings.Contains(s, "--authtoken") || !strings.Contains(s, "cat /run/secrets/ngrok_authtoken") {
		t.Error("tunnel/start.sh must read the authtoken from the secret into NGROK_AUTHTOKEN")
	}
}
