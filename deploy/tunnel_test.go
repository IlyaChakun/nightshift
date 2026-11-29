package deploy_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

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
	if strings.Contains(s, "--authtoken") || !strings.Contains(s, "/run/secrets/ngrok_authtoken}") || !strings.Contains(s, `NGROK_AUTHTOKEN=$(cat "$secret")`) {
		t.Error("tunnel/start.sh must read the authtoken from the secret into NGROK_AUTHTOKEN")
	}
}

// fakeTunnel runs tunnel/start.sh with a fake ngrok that prints line and exits 1, and returns the
// running command, its combined output and the file that counts the ngrok starts.
func fakeTunnel(t *testing.T, line string) (*exec.Cmd, *bufio.Scanner, string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	ngrok := "#!/bin/sh\necho x >> " + calls + "\necho '" + line + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "ngrok"), []byte(ngrok), 0o700); err != nil { //nolint:gosec // the fake ngrok must be executable
		t.Fatal(err)
	}
	secret := filepath.Join(dir, "token")
	if err := os.WriteFile(secret, []byte("not-a-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "tunnel/start.sh")
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "TMPDIR=" + dir, "NIGHTSHIFT_TUNNEL_SECRET=" + secret,
		"NIGHTSHIFT_TUNNEL_URL=https://example.ngrok-free.dev", "NIGHTSHIFT_TUNNEL_RETRY=60"}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout, cmd.Stderr = w, w
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so cleanup ends the script's children too
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); _ = r.Close() })
	return cmd, bufio.NewScanner(r), calls
}

// TestTunnelSaysPlainlyWhenTheDomainIsHeldElsewhere: an "endpoint already online" error is said in
// plain words and waits for the retry instead of restart-looping; a stop ends the wait cleanly.
func TestTunnelSaysPlainlyWhenTheDomainIsHeldElsewhere(t *testing.T) {
	t.Parallel()
	cmd, out, calls := fakeTunnel(t, "ERROR: failed to start tunnel: The endpoint is already online. ERR_NGROK_334")
	found := make(chan bool, 1)
	go func() {
		for out.Scan() {
			if strings.Contains(out.Text(), "already online from another ngrok agent") {
				found <- true
				return
			}
		}
		found <- false
	}()
	select {
	case ok := <-found:
		if !ok {
			t.Fatal("no plain message about the domain held elsewhere")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no plain message within 10s")
	}
	if n, _ := os.ReadFile(filepath.Clean(calls)); strings.Count(string(n), "x") != 1 {
		t.Fatalf("ngrok started %d times, want once before the retry", strings.Count(string(n), "x"))
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("a stop during the wait must exit 0: %v", err)
	}
}

// TestTunnelExitsOnOtherFailures: any other ngrok failure exits non-zero, so Docker restarts it.
func TestTunnelExitsOnOtherFailures(t *testing.T) {
	t.Parallel()
	cmd, out, _ := fakeTunnel(t, "ERROR: dial tcp: connection refused")
	go func() {
		for out.Scan() {
		}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("another failure must exit non-zero")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("start.sh did not exit on another failure")
	}
}
