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

// fakeNgrok writes a fake ngrok that prints line and exits 1, and the token file, and returns the
// directory. Call it before t.Parallel: a parallel test that forks while this file is open for
// writing keeps the descriptor in its child until exec, and the script's exec of ngrok then fails
// with "Text file busy" (go.dev/issue/22315).
func fakeNgrok(t *testing.T, line string) string {
	t.Helper()
	dir := t.TempDir()
	ngrok := "#!/bin/sh\necho x >> " + filepath.Join(dir, "calls") + "\necho '" + line + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "ngrok"), []byte(ngrok), 0o700); err != nil { //nolint:gosec // the fake ngrok must be executable
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "token"), []byte("not-a-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// tunnel is tunnel/start.sh running with the fake ngrok of dir. One goroutine waits for it; the
// tests read the result from exited and err.
type tunnel struct {
	cmd    *exec.Cmd
	out    *bufio.Scanner
	calls  string
	exited chan struct{}
	err    error // set before exited closes
}

func startTunnel(t *testing.T, dir string) *tunnel {
	t.Helper()
	cmd := exec.Command("/bin/sh", "tunnel/start.sh") //nolint:noctx // the cleanup below stops it; a context kill would race the single Wait
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "TMPDIR=" + dir, "NIGHTSHIFT_TUNNEL_SECRET=" + filepath.Join(dir, "token"),
		"NIGHTSHIFT_TUNNEL_URL=https://example.ngrok-free.dev", "NIGHTSHIFT_TUNNEL_RETRY=60"}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout, cmd.Stderr = w, w
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so a kill reaches the script's children too
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	tu := &tunnel{cmd: cmd, out: bufio.NewScanner(r), calls: filepath.Join(dir, "calls"), exited: make(chan struct{})}
	go func() { tu.err = cmd.Wait(); close(tu.exited) }()
	t.Cleanup(func() {
		// Signal the group only while the script is not reaped, so its pid still holds the group id.
		select {
		case <-tu.exited:
		default:
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		<-tu.exited
		_ = r.Close()
	})
	return tu
}

// scan reads the output until match is true for a line, logging every line so a failure shows
// what the script said; it reports whether a line matched before the output ended.
func (tu *tunnel) scan(t *testing.T, match func(string) bool) bool {
	for tu.out.Scan() {
		t.Log("start.sh: " + tu.out.Text())
		if match(tu.out.Text()) {
			return true
		}
	}
	return false
}

// TestTunnelSaysPlainlyWhenTheDomainIsHeldElsewhere: an "endpoint already online" error is said in
// plain words and waits for the retry instead of restart-looping; a stop ends the wait cleanly.
func TestTunnelSaysPlainlyWhenTheDomainIsHeldElsewhere(t *testing.T) {
	dir := fakeNgrok(t, "ERROR: failed to start tunnel: The endpoint is already online. ERR_NGROK_334")
	t.Parallel()
	tu := startTunnel(t, dir)
	found := make(chan bool, 1)
	go func() {
		found <- tu.scan(t, func(l string) bool { return strings.Contains(l, "already online from another ngrok agent") })
	}()
	select {
	case ok := <-found:
		if !ok {
			<-tu.exited
			t.Fatalf("no plain message about the domain held elsewhere; start.sh ended with %v", tu.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no plain message within 10s")
	}
	if n, _ := os.ReadFile(filepath.Clean(tu.calls)); strings.Count(string(n), "x") != 1 {
		t.Fatalf("ngrok started %d times, want once before the retry", strings.Count(string(n), "x"))
	}
	if err := tu.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-tu.exited:
		if tu.err != nil {
			t.Fatalf("a stop during the wait must exit 0: %v", tu.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("start.sh did not stop within 10s")
	}
}

// TestTunnelExitsOnOtherFailures: any other ngrok failure exits non-zero, so Docker restarts it.
func TestTunnelExitsOnOtherFailures(t *testing.T) {
	dir := fakeNgrok(t, "ERROR: dial tcp: connection refused")
	t.Parallel()
	tu := startTunnel(t, dir)
	scanned := make(chan struct{})
	go func() { tu.scan(t, func(string) bool { return false }); close(scanned) }()
	select {
	case <-tu.exited:
		<-scanned // the output ends with the script; no line is logged after the test
		if tu.err == nil {
			t.Fatal("another failure must exit non-zero")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("start.sh did not exit on another failure")
	}
}
