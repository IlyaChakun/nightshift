package deploy_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestTunnelOnlyInItsProfile (T6): without the tunnel profile nothing reaches the remote door;
// with it, the ngrok agent shares nightshift's loopback, publishes no port, is not root and holds
// only its own token, and no other service holds that token.
func TestTunnelOnlyInItsProfile(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	type tunnelService struct {
		service     `yaml:",inline"`
		NetworkMode string `yaml:"network_mode"`
		User        string `yaml:"user"`
	}
	var c struct {
		Services map[string]tunnelService `yaml:"services"`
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
	if tun.NetworkMode != "service:nightshift" || len(tun.Networks) != 0 || len(tun.Ports) != 0 {
		t.Errorf("tunnel must share nightshift's network and publish nothing: %q %v %v", tun.NetworkMode, tun.Networks, tun.Ports)
	}
	if !tun.ReadOnly || !slices.Equal(tun.CapDrop, []string{"ALL"}) || tun.User == "" || tun.User == "0" {
		t.Error("tunnel must run read-only, without capabilities and not as root")
	}
	if len(tun.Secrets) != 1 || tun.Secrets[0].Source != "ngrok_authtoken" {
		t.Errorf("tunnel secrets = %v, want only ngrok_authtoken", tun.Secrets)
	}
	for name, s := range c.Services {
		if name != "tunnel" && holds(s.service, "ngrok_authtoken") {
			t.Errorf("%s holds ngrok_authtoken", name)
		}
		if name != "tunnel" && s.NetworkMode != "" {
			t.Errorf("%s shares another service's network", name)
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
