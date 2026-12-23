package deploy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stableRepo runs scripts/stable.sh against a temporary repository with a tag `new`, a running
// release `old` and a docker stand-in that logs every call.
type stableRepo struct {
	t                     *testing.T
	dir, state, bin, logf string
}

func newStableRepo(t *testing.T, oldDrains bool) *stableRepo {
	t.Helper()
	r := &stableRepo{t: t, dir: t.TempDir(), state: t.TempDir(), bin: t.TempDir()}
	r.logf = filepath.Join(t.TempDir(), "calls")
	script, err := os.ReadFile("../scripts/stable.sh")
	if err != nil {
		t.Fatal(err)
	}
	write(t, r.dir, "scripts/stable.sh", string(script))
	write(t, r.dir, "deploy/docker-compose.yml", "services: {}\n")
	write(t, r.dir, "deploy/secrets/token", "x")
	write(t, r.state, "config/instance.yaml", "name: t\n")
	write(t, r.state, "env", "")
	write(t, r.state, "current", "old\n")
	runner := "package runner\n"
	if oldDrains {
		runner += "const DrainedMsg = \"worker drained\"\n"
	}
	write(t, r.state, "releases/old/internal/execution/runner/runner.go", runner)
	// docker: the worker runs; its log holds a drained line of an earlier run, and a new one from the
	// third read on ($DRAIN_AFTER).
	write(t, r.bin, "docker", `#!/bin/sh
echo "docker $*" >>"$CALLS"
case "$*" in
*"ps -q --status running worker"*) echo c1 ;;
*"ps -q --status running ui"*) [ -z "$UI_RUNNING" ] || echo u1 ;;
*"--no-deps ui"*) [ -z "$UI_UP_FAIL" ] || exit 1 ;;
*"ps -q --status running tunnel"*) [ -z "$TUNNEL_RUNNING" ] || echo t1 ;;
*"--no-deps tunnel"*) [ -z "$TUNNEL_UP_FAIL" ] || exit 1 ;;
*" logs "*)
  echo '{"level":"INFO","msg":"worker drained"}'
  n=$(grep -c ' logs ' "$CALLS")
  [ "$n" -lt "${DRAIN_AFTER:-3}" ] || echo '{"level":"INFO","msg":"worker drained"}' ;;
esac
`)
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "init"},
		{"tag", "new"},
	} {
		if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", r.dir}, args...)...).CombinedOutput(); err != nil { //nolint:gosec // fixed arguments in a temporary repository
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return r
}

func write(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil { //nolint:gosec // G306: the test runs these scripts
		t.Fatal(err)
	}
}

func (r *stableRepo) up(env ...string) (string, string, error) {
	r.t.Helper()
	return r.stable([]string{"up", "new"}, env...)
}

func (r *stableRepo) stable(args []string, env ...string) (string, string, error) {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "bash", append([]string{filepath.Join(r.dir, "scripts/stable.sh")}, args...)...)             //nolint:gosec // the script under test
	cmd.Env = append(os.Environ(), "NIGHTSHIFT_STABLE_HOME="+r.state, "NIGHTSHIFT_STABLE_SECRETS="+filepath.Join(r.dir, "deploy/secrets"), //nolint:forbidigo // the script needs the test's PATH with the stand-in first
		"PATH="+r.bin+":"+os.Getenv("PATH"), "CALLS="+r.logf, "NIGHTSHIFT_DRAIN_POLL_SECONDS=0") //nolint:forbidigo // as above
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	calls, _ := os.ReadFile(r.logf)
	return string(out), string(calls), err
}

// at is the position of the first call that holds s, or -1.
func at(calls, s string) int { return strings.Index(calls, s) }

// The old worker finishes its job before the new release starts, so a switch cuts no job off
// (ADR 0036). The drained worker is stopped, because up would not recreate an unchanged container.
func TestASwitchDrainsTheOldWorkerFirst(t *testing.T) {
	t.Parallel()
	r := newStableRepo(t, true)
	out, calls, err := r.up()
	if err != nil {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
	build, kill := at(calls, " build"), at(calls, "kill -s SIGUSR1 worker")
	stop, up := at(calls, "stop worker"), at(calls, "up -d --remove-orphans")
	if build < 0 || kill < build || stop < kill || up < stop {
		t.Fatalf("want build, drain signal, stop, up in that order:\n%s", calls)
	}
	if !strings.Contains(calls, filepath.Join(r.state, "releases/old/deploy/docker-compose.yml")+" --profile obs --profile deploy kill") {
		t.Errorf("the drain did not go to the old release:\n%s", calls)
	}
	if strings.Count(calls, " logs ") != 3 || !strings.Contains(out, "is stopped") {
		t.Errorf("the switch did not wait for the drained line:\n%s\n%s", out, calls)
	}
}

// A job past the drain timeout is cut off as before; the switch goes on.
func TestADrainPastItsTimeoutStillSwitches(t *testing.T) {
	t.Parallel()
	r := newStableRepo(t, true)
	out, calls, err := r.up("DRAIN_AFTER=99", "NIGHTSHIFT_DRAIN_SECONDS=0")
	if err != nil || !strings.Contains(out, "still busy") || at(calls, "up -d") < at(calls, "stop worker") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}

// A release from before drain ignores the signal and never logs the line, so it gets none rather
// than a wait of the whole timeout.
func TestAReleaseWithoutDrainGetsNoSignal(t *testing.T) {
	t.Parallel()
	r := newStableRepo(t, false)
	out, calls, err := r.up()
	if err != nil || strings.Contains(calls, "SIGUSR1") || !strings.Contains(out, "cannot drain") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}

// The web UI of a tag starts alone: the core and the worker are not touched (ADR 0036).
func TestTheUIOfATagStartsAlone(t *testing.T) {
	t.Parallel()
	r := newStableRepo(t, true)
	out, calls, err := r.stable([]string{"ui", "new"})
	if err != nil {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
	newFile := filepath.Join(r.state, "releases/new/deploy/docker-compose.yml")
	if !strings.Contains(calls, newFile+" --profile obs --profile deploy --profile ui build ui") ||
		!strings.Contains(calls, "--profile ui up -d --no-deps ui") || strings.Contains(calls, "worker") {
		t.Fatalf("want only the ui built and started:\n%s", calls)
	}
	if got, _ := os.ReadFile(filepath.Join(r.state, "ui")); strings.TrimSpace(string(got)) != "new" {
		t.Errorf("ui tag: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(r.state, "current")); strings.TrimSpace(string(got)) != "old" {
		t.Errorf("the running release moved: %q", got)
	}
}

// A running web UI follows a full switch; one that is not running stays off.
func TestARunningUIFollowsTheRelease(t *testing.T) {
	t.Parallel()
	for running, want := range map[string]bool{"1": true, "": false} {
		r := newStableRepo(t, true)
		write(t, r.state, "ui", "old\n")
		out, calls, err := r.up("UI_RUNNING=" + running)
		if err != nil {
			t.Fatalf("%v: %s\n%s", err, out, calls)
		}
		if got := strings.Contains(calls, "--no-deps ui"); got != want {
			t.Errorf("ui running %q: restarted %v, want %v:\n%s", running, got, want, calls)
		}
		// Without a running UI no older UI tag stays recorded for a later rollback to pick.
		if _, err := os.Stat(filepath.Join(r.state, "ui")); (err == nil) != want {
			t.Errorf("ui running %q: ui tag recorded %v", running, err == nil)
		}
	}
}

// A running tunnel is recreated after both doctors; one that is off, or a first install, stays off.
func TestARunningTunnelFollowsTheRelease(t *testing.T) {
	t.Parallel()
	for running, want := range map[string]bool{"1": true, "": false} {
		r := newStableRepo(t, true)
		out, calls, err := r.up("TUNNEL_RUNNING=" + running)
		if err != nil {
			t.Fatalf("%v: %s\n%s", err, out, calls)
		}
		if got := strings.Contains(calls, "--profile tunnel up -d --no-deps tunnel"); got != want {
			t.Errorf("tunnel running %q: restarted %v, want %v:\n%s", running, got, want, calls)
		}
		if want {
			check, up, drain := at(calls, "--profile tunnel ps -q --status running tunnel"), at(calls, "--profile tunnel up -d --no-deps tunnel"), at(calls, " kill ")
			if check < 0 || check >= drain || drain >= at(calls, "doctor --worker") || at(calls, "doctor --worker") >= up {
				t.Errorf("order wrong:\n%s", calls)
			}
		}
	}
	// No previous release: nothing to ask, nothing started.
	r := newStableRepo(t, true)
	if err := os.Remove(filepath.Join(r.state, "current")); err != nil {
		t.Fatal(err)
	}
	if out, calls, err := r.up("TUNNEL_RUNNING=1"); err != nil || strings.Contains(calls, "tunnel") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}

// A tunnel that does not start is named with the retry command; the release stays.
func TestATunnelThatFailsAfterASwitchIsNamed(t *testing.T) {
	t.Parallel()
	r := newStableRepo(t, true)
	out, calls, err := r.up("TUNNEL_RUNNING=1", "TUNNEL_UP_FAIL=1")
	if err != nil || !strings.Contains(out, "scripts/stable.sh compose --profile tunnel up -d --no-deps tunnel") || !strings.Contains(out, "stable: new is running") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
	if b, _ := os.ReadFile(filepath.Join(r.state, "current")); strings.TrimSpace(string(b)) != "new" {
		t.Errorf("current = %q", b)
	}
}

// With the UI and the tunnel running, each is restarted on the new tag.
func TestTheUIAndTheTunnelBothFollow(t *testing.T) {
	t.Parallel()
	r := newStableRepo(t, true)
	out, calls, err := r.up("UI_RUNNING=1", "TUNNEL_RUNNING=1")
	if err != nil || !strings.Contains(calls, "--no-deps ui") || !strings.Contains(calls, "--no-deps tunnel") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}

// A UI that does not start after a switch is named with the command to retry, and its tag is not
// recorded as running (review of B2: a subshell ran on past the failure).
func TestAUIThatFailsAfterASwitchIsNamed(t *testing.T) {
	t.Parallel()
	r := newStableRepo(t, true)
	out, calls, err := r.up("UI_RUNNING=1", "UI_UP_FAIL=1")
	if err != nil || !strings.Contains(out, "retry: scripts/stable.sh ui new") || strings.Contains(out, "the ui of new is running") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
	if _, err := os.Stat(filepath.Join(r.state, "ui")); err == nil {
		t.Error("the tag of a UI that did not start was recorded")
	}
}

// A release with the shared subscription lock creates its external volume before it starts and
// mounts it through docker-compose.sublease.yml (ADR 0036).
func TestAReleaseWithTheLockMountsTheSharedVolume(t *testing.T) {
	t.Parallel()
	r := newStableRepo(t, true)
	write(t, r.dir, "deploy/docker-compose.sublease.yml", "services: {}\n")
	for _, args := range [][]string{
		{"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "lease"},
		{"tag", "-f", "new"},
	} {
		if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", r.dir}, args...)...).CombinedOutput(); err != nil { //nolint:gosec // fixed arguments in a temporary repository
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	out, calls, err := r.up()
	if err != nil {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
	create, up := at(calls, "docker volume create nightshift-sublease"), at(calls, "up -d --remove-orphans")
	lease := filepath.Join(r.state, "releases/new/deploy/docker-compose.sublease.yml")
	if create < 0 || up < create || !strings.Contains(calls, "-f "+lease+" --profile obs --profile deploy up -d") {
		t.Fatalf("want the volume created, then up with the lock file:\n%s", calls)
	}
}
