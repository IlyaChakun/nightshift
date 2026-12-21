package deploy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// upgradeRepo is a repository with the upgrade script, stand-ins for the scripts it calls and
// for docker and gh, and a log of what was called.
type upgradeRepo struct {
	t         *testing.T
	dir, bin  string
	log       string
	drillExit string
	upExit    string // exit status of starting a new release
	services  string // what the stable instance lists after the upgrade
	state     string // the state the sandbox task reaches
	ciOK      string // what gh says about the ci-ok check; empty: completed success
	verify    string // what gh says about the verify runs of the commit
}

func newUpgradeRepo(t *testing.T) *upgradeRepo {
	t.Helper()
	r := &upgradeRepo{t: t, dir: t.TempDir(), bin: t.TempDir(), drillExit: "0", upExit: "0", state: "released"}
	r.log = filepath.Join(t.TempDir(), "calls")
	script, err := os.ReadFile("upgrade.sh")
	if err != nil {
		t.Fatal(err)
	}
	r.write(r.dir, "deploy/upgrade.sh", string(script))
	r.write(r.dir, "deploy/legacy-home.sh", "")
	r.write(r.dir, "deploy/config/instance.yaml", "name: t\n")
	r.write(r.dir, "deploy/config/tenants/example-solo/tenant.yaml", "name: example-solo\nproviders: { lead: [claude-sub], builder: [claude-sub], verifier: [claude-sub] }\n")
	r.write(r.dir, "deploy/.env", "")
	r.write(r.dir, "deploy/secrets/token", "x")
	r.write(r.dir, "scripts/drill.sh", "#!/bin/sh\necho \"drill subnet=$NIGHTSHIFT_DRILL_PREVIEW_SUBNET\" >>\"$CALLS\"\nexit \"$DRILL_EXIT\"\n")
	r.write(r.dir, "scripts/stable.sh", `#!/bin/sh
echo "stable $*" >>"$CALLS"
case "$*" in
current) cat "$NIGHTSHIFT_STABLE_HOME/current" ;;
*psql*) [ -z "$STABLE_DOWN" ] || exit 1; echo 0 ;;
"compose ps -aq worker") [ -z "$PS_AQ_FAILS" ] || [ ! -f "$NIGHTSHIFT_STABLE_HOME/paused" ] || exit 1; touch "$NIGHTSHIFT_STABLE_HOME/paused"; echo "container-$4" ;;
"compose ps -q nightshift"|"compose ps -q worker") echo "container-$4" ;;
*" ps "*) [ "$SETTLE_READ_ERROR" != services ] || exit 1; printf '%s\n' "${SERVICES:-migrate exited 0}" ;;
"compose logs "*) [ "$SETTLE_READ_ERROR" != logs ] || exit 1; printf '%s\n' "$CANDIDATE_LOGS" ;;
"ui "*) echo "$2" >"$NIGHTSHIFT_STABLE_HOME/ui" ;;
"up old-tag")
  echo "stable: to go back: scripts/stable.sh up $(cat "$NIGHTSHIFT_STABLE_HOME/current")"
  [ "${RESTORE_RESULT:-success}" != failure ] || exit 1
  echo old-tag >"$NIGHTSHIFT_STABLE_HOME/current"
  [ "${RESTORE_RESULT:-success}" = wrong-runtime ] || echo old-tag >"$NIGHTSHIFT_STABLE_HOME/running"
  ;;
up\ *)
  echo "$2" >"$NIGHTSHIFT_STABLE_HOME/current"
  [ "$INTERRUPT_ACTIVATION" != yes ] || { kill -TERM "$PPID"; exit 1; }
  echo "$2" >"$NIGHTSHIFT_STABLE_HOME/running"
  exit "${UP_EXIT:-0}" ;;
esac
`)
	r.write(r.bin, "current", "old-tag\n")
	r.write(r.bin, "running", "old-tag\n")
	// gh answers the check-runs query with $CI_OK and the workflow-runs query with $VERIFY_RUNS.
	r.write(r.bin, "gh", "#!/bin/sh\ncase \"$*\" in\n*actions/runs*) echo \"$VERIFY_RUNS\" ;;\n*) echo \"${CI_OK:-completed success}\" ;;\nesac\n")
	r.write(r.bin, "docker", `#!/bin/sh
echo "docker $*" >>"$CALLS"
case "$*" in
*"--profile deploy down --remove-orphans"|*"--profile deploy stop") [ -z "$DEV_STUCK" ] || exit 1 ;;
"compose ls "*) printf '%s\n' $LEFT_PREVIEWS ;;
*Mounts*) echo "$WORKER_MOUNTS" ;;
"inspect "*) echo "$NIGHTSHIFT_STABLE_HOME/releases/$(cat "$NIGHTSHIFT_STABLE_HOME/running")/deploy/docker-compose.yml" ;;
*"task add"*) echo 'queued task #7 in example/app: x' ;;
*"SELECT state"*) echo "$TASK_STATE" ;;
*"eval journeys"*)
  if [ -n "$JOURNEYS_HANG" ]; then
    sleep 60 & nap=$!
    trap 'kill $nap; echo "journeys stopped" >>"$CALLS"; exit 143' TERM
    echo "journeys started" >>"$CALLS"
    wait $nap
  fi
  echo "journey large-doc: task #8 in released: ok"; exit "${JOURNEYS_EXIT:-0}" ;;
esac
`)
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "scripts", "deploy/upgrade.sh"},
		{"-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "init"},
		{"remote", "add", "origin", "."},
		{"fetch", "-q", "origin"},
	} {
		r.git(args...)
	}
	return r
}

func (r *upgradeRepo) write(root, name, body string) {
	r.t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil { //nolint:gosec // G306: the test runs these scripts
		r.t.Fatal(err)
	}
}

func (r *upgradeRepo) git(args ...string) string {
	r.t.Helper()
	out, err := exec.CommandContext(r.t.Context(), "git", append([]string{"-C", r.dir}, args...)...).CombinedOutput() //nolint:gosec // fixed arguments in a temporary repository
	if err != nil {
		r.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

func (r *upgradeRepo) run(args ...string) (string, string, error) {
	r.t.Helper()
	return r.runWith("", args...)
}

// runWith runs the script with one more environment entry (empty: none).
func (r *upgradeRepo) runWith(env string, args ...string) (string, string, error) {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "bash", append([]string{filepath.Join(r.dir, "deploy/upgrade.sh")}, args...)...)                                                         //nolint:gosec // the script under test
	cmd.Env = append(os.Environ(), "NIGHTSHIFT_STABLE_HOME="+r.bin, "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.test", "PATH="+r.bin+":"+os.Getenv("PATH"), "CALLS="+r.log, //nolint:forbidigo // the script needs the test's PATH with the stand-ins first
		"DRILL_EXIT="+r.drillExit, "UP_EXIT="+r.upExit, "SERVICES="+r.services, "TASK_STATE="+r.state, "CI_OK="+r.ciOK, "VERIFY_RUNS="+r.verify, "NIGHTSHIFT_CHECK_POLL_SECONDS=0", "NIGHTSHIFT_CHECK_SETTLE_SECONDS=0")
	// The owner may export these for the stable instance; the check stack must not inherit them.
	cmd.Env = append(cmd.Env, "NIGHTSHIFT_DEPLOY_DIR=", "NIGHTSHIFT_CHECK_DEPLOY_DIR=", "NIGHTSHIFT_CHECK_PREVIEW_SUBNET=", "NIGHTSHIFT_DRILL_PREVIEW_SUBNET=", "NIGHTSHIFT_CHECK_TENANT=", "NIGHTSHIFT_RESTART=")
	if env != "" {
		cmd.Env = append(cmd.Env, env)
	}
	out, err := cmd.CombinedOutput()
	calls, _ := os.ReadFile(r.log)
	return string(out), string(calls), err
}

func TestUpgradeChecksOnlyAndChangesNothing(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	out, calls, err := r.run("--check-only")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	// The test repository pins no tools, so there is no tool install.
	// The paused worker gets no restart policy, so a Docker restart during the check cannot start
	// a second subscription session (review of DG4), and gets it back when it is woken.
	for _, want := range []string{"drill", "stable compose stop worker", "docker update --restart no container-worker", "restore-test.sh", "offsite.sh", "modcache", "docker update --restart always container-worker", "stable compose start worker"} {
		if !strings.Contains(calls, want) {
			t.Errorf("no call with %q:\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "stable up") || strings.Contains(calls, "compose run") || strings.TrimSpace(r.git("tag")) != "" {
		t.Errorf("a check changed the instance:\n%s", calls)
	}
}

// Without a verifier provider the factory fails closed and the sandbox task never reaches
// released; the check says so before it pauses the stable worker or starts anything.
func TestATenantWithoutAVerifierStopsBeforeAnythingStarts(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"flow":         "providers: { lead: [claude-sub], builder: [claude-sub] }   # verifier: [claude-sub]\n",
		"empty list":   "providers: { lead: [claude-sub], builder: [claude-sub], verifier: [] }\n",
		"block":        "providers:\n  lead:\n    - claude-sub\n  builder: [claude-sub]\nreview:\n  verifier:\n    - x\n",
		"block, empty": "providers:\n  lead: [claude-sub]\n  builder: [claude-sub]\n  verifier: []\n",
		"nested":       "providers:\n  lead: [claude-sub]\n  builder: [claude-sub]\n  cheap:\n    verifier: [claude-sub]\n",
	} {
		assertPreflightRefuses(t, name, body, "names no verifier provider")
	}
}

// Regression (Mac upgrade, 2026-12-02): the check tenant had no Lead provider, the preflight let
// it through, and journey task #86 waited in idea until it was canceled. Every role the check
// runs needs a provider; a key that only ends in the role's name does not count.
func TestATenantWithoutALeadOrBuilderStopsBeforeAnythingStarts(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ body, want string }{
		"no lead":         {"providers: { builder: [claude-sub], verifier: [claude-sub] }\n", "names no lead provider"},
		"lead in comment": {"providers:   # lead: [claude-sub]\n  builder: [claude-sub]\n  verifier: [claude-sub]\n", "names no lead provider"},
		"mislead":         {"providers: { mislead: [claude-sub], builder: [claude-sub], verifier: [claude-sub] }\n", "names no lead provider"},
		"no builder":      {"providers:\n  lead: [claude-sub]\n  verifier: [claude-sub]\n", "names no builder provider"},
	} {
		assertPreflightRefuses(t, name, c.body, c.want)
	}
}

func assertPreflightRefuses(t *testing.T, name, body, want string) {
	t.Helper()
	r := newUpgradeRepo(t)
	r.write(r.dir, "deploy/config/tenants/example-solo/tenant.yaml", body)
	out, calls, err := r.run("--check-only")
	if err == nil || !strings.Contains(out, want) || !strings.Contains(out, "lead builder verifier") {
		t.Errorf("%s: err = %v, out:\n%s", name, err, out)
	}
	if strings.Contains(calls, "stable compose stop worker") || strings.Contains(calls, "drill") {
		t.Errorf("%s: the check started before the preflight:\n%s", name, calls)
	}
}

func TestEveryFormOfAProviderPassesThePreflight(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"block list":   "providers:\n  lead: [claude-sub]\n  builder:\n    - claude-sub\n  verifier:\n    - claude-sub\n",
		"same indent":  "providers:\n  lead:\n  - claude-sub\n  builder: [claude-sub]\n  verifier:\n  - claude-sub\n",
		"quoted":       "providers:\n  \"lead\": [\"a\"]\n  builder: [a]\n  'verifier': ['claude-sub']\n",
		"flow, broken": "providers: {\n  lead: [a],\n  builder: [a],\n  verifier: [\"claude-sub\"]\n}\n",
		"flow":         "providers: {lead: [a], builder: [a], verifier: [a]}\n",
		"crlf":         "providers:\r\n  lead: [a]\r\n  builder: [a]\r\n  verifier:\r\n    - claude-sub\r\n",
	} {
		r := newUpgradeRepo(t)
		r.write(r.dir, "deploy/config/tenants/example-solo/tenant.yaml", body)
		if out, _, err := r.run("--check-only"); err != nil {
			t.Errorf("%s: %v: %s", name, err, out)
		}
	}
}

func TestThePreflightReadsTheTenantsDirectoryOfTheInstance(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	r.write(r.dir, "deploy/config/instance.yaml", "name: t\ntenants: packs/   # relative to the config directory\n")
	r.write(r.dir, "deploy/config/packs/example-solo/tenant.yaml", "providers: { lead: [a], builder: [a], verifier: [claude-sub] }\n")
	r.write(r.dir, "deploy/config/tenants/example-solo/tenant.yaml", "providers: { lead: [claude-sub], builder: [claude-sub] }\n")
	if out, _, err := r.run("--check-only"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestTheDevelopmentStackRunsTheDeployProfileOnItsOwnPreviewNetwork(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	r.write(r.bin, "docker", "#!/bin/sh\necho \"docker $* subnet=$NIGHTSHIFT_PREVIEW_SUBNET dir=$NIGHTSHIFT_DEPLOY_DIR prefix=$NIGHTSHIFT_ENV_PREFIX\" >>\"$CALLS\"\ncase \"$*\" in\n*\"task add\"*) echo 'queued task #7 in example/app: x' ;;\n*\"SELECT state\"*) echo \"$TASK_STATE\" ;;\nesac\n")
	out, calls, err := r.run("--check-only")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	// The removal of an earlier run's leftovers is the one call without the stack's files: it
	// runs before the commit is exported, on whatever the project still holds, and before the drill.
	const leftovers = "docker compose -p deploy down --remove-orphans subnet="
	if i, j := strings.Index(calls, leftovers), strings.Index(calls, "drill subnet="); i < 0 || j < i {
		t.Errorf("the leftovers of an earlier run are not removed before the drill:\n%s", calls)
	}
	calls = strings.Replace(calls, leftovers, "leftovers removed subnet=", 1)
	for line := range strings.SplitSeq(calls, "\n") {
		if strings.HasPrefix(line, "docker compose -p deploy ") && !strings.Contains(line, "--profile deploy") {
			t.Errorf("a development stack call without the deploy profile: %s", line)
		}
	}
	if !strings.Contains(calls, "drill subnet=10.231.252.0/24") {
		t.Errorf("the drill did not get its own preview subnet:\n%s", calls)
	}
	// A call's script may span lines, so the environment is checked on the calls as a whole.
	if n, ok := strings.Count(calls, "docker compose -p deploy "), strings.Count(calls, "subnet=10.231.253.0/24 dir=/tmp/nightshift-deploy-check prefix=nscheck"); n == 0 || n != ok {
		t.Errorf("%d development stack calls, %d with its own subnet and checkouts:\n%s", n, ok, calls)
	}
}

func TestAFailedCheckTagsNothingAndWakesTheStableWorker(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		drill, state string
		paused       bool
	}{
		"drill":        {drill: "1", state: "released"},
		"sandbox task": {drill: "0", state: "escalated", paused: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newUpgradeRepo(t)
			r.drillExit, r.state = tc.drill, tc.state
			out, calls, err := r.run()
			if err == nil {
				t.Fatalf("passed: %s", out)
			}
			if strings.Contains(calls, "stable up") || strings.TrimSpace(r.git("tag")) != "" {
				t.Errorf("a failed check upgraded:\n%s", calls)
			}
			if got := strings.Contains(calls, "stable compose start worker"); got != tc.paused {
				t.Errorf("worker started again: %v, want %v\n%s", got, tc.paused, calls)
			}
		})
	}
}

func TestUpgradeTagsAndStartsTheNewRelease(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	out, calls, err := r.run()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	tag := strings.TrimSpace(r.git("tag"))
	up := strings.Index(calls, "stable up "+tag)
	if !strings.HasPrefix(tag, "factory-stable-") || up < 0 {
		t.Fatalf("tag %q:\n%s", tag, calls)
	}
	// The old CLI state leaves the shared agent HOME as root, after the release is up (M5).
	if move := strings.Index(calls, "stable compose run --rm --no-deps -T --user 0 --cap-add DAC_OVERRIDE --cap-add FOWNER --entrypoint sh worker -s -- /home/agent"); move < up {
		t.Errorf("the legacy HOME state was not moved after the upgrade:\n%s", calls)
	}
	// One subscription session at a time: the development stack is gone before the stable
	// worker starts again.
	if down := strings.Index(calls, " down"); down < 0 || down > up {
		t.Errorf("the development stack was not stopped before the upgrade:\n%s", calls)
	}
}

func TestAReleaseThatDoesNotStartIsRolledBack(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	r.upExit = "1"
	out, calls, err := r.run()
	if err == nil || !strings.Contains(calls, "stable up old-tag") || !strings.Contains(out, "old-tag is running again") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
	// Review of DG4: up of an unchanged release keeps the paused worker's container and its
	// restart policy no, so the worker would stay down after the next Docker restart.
	if !strings.HasSuffix(strings.TrimSpace(calls), "docker update --restart always container-worker") {
		t.Errorf("the stable worker did not get its restart policy back last:\n%s", calls)
	}
}

// A file that pins no agent CLI version must not end the run without a word.
func TestEnvFilesWithoutVersionsAreFine(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	r.write(r.bin, "env", "NIGHTSHIFT_TELEMETRY=0\n")
	if out, _, err := r.run("--check-only"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestUpgradeRestoresPreviousReleaseAfterLateFailure(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, services, env, cause string
	}{
		{"service stopped", "worker exited 1", "", "worker exited 1"},
		{"error in logs", "", "CANDIDATE_LOGS=worker | level=error", "level=error"},
		{"service list unreadable", "", "SETTLE_READ_ERROR=services", "cannot list the stable services"},
		{"logs unreadable", "", "SETTLE_READ_ERROR=logs", "cannot read the stable logs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newUpgradeRepo(t)
			r.services = tc.services
			out, calls, err := r.runWith(tc.env)
			if err == nil || !strings.Contains(out, tc.cause) || !strings.Contains(out, "old-tag is running again") {
				t.Fatalf("upgrade result: %v\n%s", err, out)
			}
			running, err := os.ReadFile(filepath.Join(r.bin, "running"))
			if err != nil || strings.TrimSpace(string(running)) != "old-tag" || strings.Count(calls, "stable up old-tag\n") != 1 {
				t.Fatalf("restored release: %q, %v\n%s", running, err, calls)
			}
		})
	}
}

func TestInterruptedActivationLeavesWorkerRecoveryWithTheOperator(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	out, calls, err := r.runWith("INTERRUPT_ACTIVATION=yes")
	if err == nil || !strings.Contains(out, "scripts/stable.sh up old-tag") || strings.Contains(calls, "stable compose start worker") {
		t.Fatalf("interrupted activation: %v\n%s\n%s", err, out, calls)
	}
	// Review of DG4: the paused worker keeps `no`, or a Docker restart would start the old worker
	// beside a half-switched release.
	if strings.Contains(calls, "--restart always") {
		t.Errorf("an interrupted switch gave the paused worker its restart policy back:\n%s", calls)
	}
}

// Review of DG4: when the worker cannot be found, cleanup says so instead of leaving it at `no`.
func TestAWorkerPolicyThatCannotBeRestoredIsReported(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	r.state = "escalated" // the check fails after the stable worker was paused
	out, calls, err := r.runWith("PS_AQ_FAILS=yes")
	if err == nil || !strings.Contains(out, "give the stable worker its restart policy") {
		t.Errorf("err = %v, out:\n%s\n%s", err, out, calls)
	}
}

func TestUpgradeClarifiesWhichTagToKeepAfterRecovery(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	r.upExit = "1"
	out, _, err := r.run()
	tag := strings.TrimSpace(r.git("tag"))
	if err == nil || !strings.Contains(out, "ignore the launcher's hint to go back to "+tag) {
		t.Fatalf("operator recovery guidance: %v\n%s", err, out)
	}
}

func TestUpgradeReportsUnconfirmedRecovery(t *testing.T) {
	t.Parallel()
	for _, result := range []string{"failure", "wrong-runtime"} {
		t.Run(result, func(t *testing.T) {
			t.Parallel()
			r := newUpgradeRepo(t)
			r.services = "worker restarting 1"
			out, calls, err := r.runWith("RESTORE_RESULT=" + result)
			if err == nil || !strings.Contains(out, "worker restarting 1") || !strings.Contains(out, "scripts/stable.sh up old-tag") ||
				strings.Contains(out, "old-tag is running again") || strings.Count(calls, "stable up old-tag\n") != 1 || strings.Contains(calls, "stable compose start worker") {
				t.Fatalf("upgrade result: %v\n%s\n%s", err, out, calls)
			}
		})
	}
}

// The obs profile adds grafana-login, a one-shot that ends "exited 0" like migrate. It must not
// fail the upgrade, and a one-shot that failed (exit 1) still must.
func TestOneShotServicesThatExitedCleanlyAreFine(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	r.services = "migrate exited 0\ngrafana-login exited 0\nworker running 0"
	if out, _, err := r.run(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	r = newUpgradeRepo(t)
	r.services = "migrate exited 0\ngrafana-login exited 1\nworker running 0"
	out, _, err := r.run()
	if err == nil || !strings.Contains(out, "grafana-login exited 1") {
		t.Fatalf("a failed one-shot was not reported: %v: %s", err, out)
	}
}

// A queued verify run replaced by a newer push is canceled and never creates ci-ok. The script
// must say so at once (a real run waited the whole ci timeout), and must keep waiting while a
// run of the commit is still alive.
func TestUpgradeStopsAtOnceWhenTheVerifyRunWasCancelled(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		verify   string
		wantFast bool
	}{
		"canceled":                      {verify: "completed cancelled", wantFast: true}, //nolint:misspell // GitHub's conclusion value
		"canceled, then a rerun queued": {verify: "completed cancelled,queued null"},     //nolint:misspell // GitHub's conclusion value
		"no run yet":                    {verify: ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newUpgradeRepo(t)
			r.ciOK, r.verify = "null null", tc.verify
			out, calls, err := r.runWith("NIGHTSHIFT_CHECK_CI_SECONDS=0")
			if err == nil || strings.Contains(calls, "drill") || strings.Contains(calls, "stable up") {
				t.Fatalf("went on without ci-ok: %v\n%s\n%s", err, out, calls)
			}
			if got := strings.Contains(out, "before ci-ok ran"); got != tc.wantFast {
				t.Errorf("says canceled: %v, want %v\n%s", got, tc.wantFast, out)
			}
		})
	}
}

// legacy-home.sh moves the pre-#310 CLI state into a closed directory, keeps it, leaves the
// tenants' own HOMEs alone, and moves nothing on a second run (phase 5 M5).
func TestLegacyHomeStateIsMovedAndKept(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	for _, d := range []string{".claude", ".codex", "tenants/example-solo/.claude"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func() string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "sh", "legacy-home.sh", home).CombinedOutput() //nolint:gosec // the script under test
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	if out := run(); !strings.Contains(out, "moved: .claude .claude.json .codex") {
		t.Fatalf("output %q", out)
	}
	root := filepath.Join(home, ".pre-tenant-state")
	info, err := os.Stat(root)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("%s: %v, %v; want mode 0700", root, info, err)
	}
	kept, err := filepath.Glob(filepath.Join(root, "*", ".claude.json"))
	if err != nil || len(kept) != 1 {
		t.Fatalf("the state was not kept: %v %v", kept, err)
	}
	for _, name := range []string{".claude", ".claude.json", ".codex"} {
		if _, err := os.Lstat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Errorf("%s is still in the shared HOME", name)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "tenants/example-solo/.claude")); err != nil {
		t.Errorf("a tenant HOME was touched: %v", err)
	}
	if out := run(); !strings.Contains(out, "moved: nothing") {
		t.Fatalf("second run: %q", out)
	}
}

// The agent owns the HOME and may plant .pre-tenant-state as a link to catch the moved state;
// the script sets it aside and moves into a directory of its own (review of M5).
func TestLegacyHomeIgnoresAPlantedTarget(t *testing.T) {
	t.Parallel()
	home, catch := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(catch, filepath.Join(home, ".pre-tenant-state")); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), "sh", "legacy-home.sh", home).CombinedOutput() //nolint:gosec // the script under test
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if entries, _ := os.ReadDir(catch); len(entries) != 0 {
		t.Fatalf("the state went through the planted link: %v", entries)
	}
	info, err := os.Lstat(filepath.Join(home, ".pre-tenant-state"))
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("no own directory: %v %v", info, err)
	}
	if kept, _ := filepath.Glob(filepath.Join(home, ".pre-tenant-state", "*", ".codex")); len(kept) != 1 {
		t.Fatalf("the state was not kept: %s", out)
	}
}

// Regression (Mac upgrade, 2026-11-29 08:45 UTC): inside the check tenant's quiet hours the
// factory held the sandbox task's release, and the check failed with "still in 'merging'". The
// development stack gets a copy of deploy/config in which the check tenant may release in quiet
// hours, whatever form its schedule has; the owner's file is not changed.
func TestTheCheckTenantMayReleaseInQuietHoursOnTheDevelopmentStackOnly(t *testing.T) {
	t.Parallel()
	const head = "name: example-solo\nproviders: { lead: [claude-sub], builder: [claude-sub], verifier: [claude-sub] }\n"
	for name, schedule := range map[string]string{
		"flow":        "schedule: { timezone: UTC, quiet_hours: \"22:00-09:00\" }\n",
		"empty flow":  "schedule: {}\n",
		"block":       "schedule:\n    timezone: UTC   # four spaces\n    quiet_hours: \"22:00-09:00\"\nreview: { mode: off }\n",
		"block, last": "schedule:\n",
		"set false":   "schedule:\n  quiet_hours: \"22:00-09:00\"\n  releases_in_quiet_hours: false\n",
		"none":        "",
		"crlf":        "schedule:\r\n  quiet_hours: \"22:00-09:00\"\r\n",
		"comment":     "schedule: { quiet_hours: \"22:00-09:00\" } # releases_in_quiet_hours: false is the default\n",
		"null":        "schedule: ~\n",
		"no value":    "schedule:\n  quiet_hours: \"22:00-09:00\"\n  releases_in_quiet_hours:\n",
		"symlink":     "schedule: { quiet_hours: \"22:00-09:00\" }\n",
	} {
		owner := head + schedule
		got, ownerFile := checkStackTenant(t, name, owner)
		var doc struct {
			Name      string         `yaml:"name"`
			Providers map[string]any `yaml:"providers"`
			Review    map[string]any `yaml:"review"`
			Schedule  struct {
				Timezone   string `yaml:"timezone"`
				QuietHours string `yaml:"quiet_hours"`
				Releases   bool   `yaml:"releases_in_quiet_hours"`
			} `yaml:"schedule"`
		}
		if err := yaml.Unmarshal(got, &doc); err != nil {
			t.Fatalf("%s: the copy is no longer YAML: %v\n%s", name, err, got)
		}
		if !doc.Schedule.Releases || doc.Name != "example-solo" || doc.Providers["verifier"] == nil {
			t.Errorf("%s: copy = %+v\n%s", name, doc, got)
		}
		if strings.Contains(schedule, "quiet_hours") && doc.Schedule.QuietHours != "22:00-09:00" {
			t.Errorf("%s: the copy lost the quiet hours:\n%s", name, got)
		}
		if strings.Contains(schedule, "review") && doc.Review["mode"] == nil {
			t.Errorf("%s: the copy lost a key after the schedule:\n%s", name, got)
		}
		if mine, _ := os.ReadFile(ownerFile); string(mine) != owner { //nolint:gosec // G304: the test's own file
			t.Errorf("%s: the owner's tenant.yaml changed:\n%s", name, mine)
		}
	}
}

// checkStackTenant runs the check with owner as the check tenant's tenant.yaml ("symlink": with
// deploy/config a link to another folder) and returns the file the development stack mounted and
// the path of the owner's file.
func checkStackTenant(t *testing.T, name, owner string) (mounted []byte, ownerFile string) {
	t.Helper()
	r := newUpgradeRepo(t)
	r.write(r.dir, "deploy/config/tenants/example-solo/tenant.yaml", owner)
	ownerFile = filepath.Join(r.dir, "deploy/config/tenants/example-solo/tenant.yaml")
	if name == "symlink" { // the owner's own folder: never written through
		target := filepath.Join(t.TempDir(), "config")
		if err := os.Rename(filepath.Join(r.dir, "deploy/config"), target); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(r.dir, "deploy/config")); err != nil {
			t.Fatal(err)
		}
		ownerFile = filepath.Join(target, "tenants/example-solo/tenant.yaml")
	}
	// The stand-in copies the tenant file the development stack mounts when it starts.
	seen := filepath.Join(t.TempDir(), "tenant.yaml")
	r.write(r.bin, "docker", `#!/bin/sh
echo "docker $*" >>"$CALLS"
case "$*" in
*" up -d "*) cp "$NIGHTSHIFT_CONFIG/tenants/example-solo/tenant.yaml" "`+seen+`" ;;
*"task add"*) echo 'queued task #7 in example/app: x' ;;
*"SELECT state"*) echo "$TASK_STATE" ;;
esac
`)
	if out, _, err := r.run("--check-only"); err != nil {
		t.Fatalf("%s: %v: %s", name, err, out)
	}
	mounted, err := os.ReadFile(seen) //nolint:gosec // G304: a file of the test's own temporary directory
	if err != nil {
		t.Fatalf("%s: the development stack did not start on a config copy: %v", name, err)
	}
	return mounted, ownerFile
}

// Regression (Mac upgrades, 2026-11-29 09:15 UTC and 2026-12-02): an earlier check task held the
// only preview slot, and smoke tasks of 2026-11-25 kept failing and filled the logs. The earlier
// check tasks are canceled before the checks, each one even when a cancel reads stdin; one the
// factory refuses to cancel does not stop the check. Every other open task is left as it is, and
// the log step leaves out its lines, but not those of a task this run starts.
func TestEarlierTasksAreCanceledOrLeftOutOfTheLogs(t *testing.T) {
	t.Parallel()
	stub := `#!/bin/sh
echo "docker $*" >>"$CALLS"
case "$*" in
*"string_agg"*) echo '16|17' ;;
*"SELECT id FROM book.tasks"*) printf '5\n6\n' ;;
*"nightshift cancel --tenant example-solo 6"*) cat >/dev/null; echo "nightshift cancel: task 6 is in merging and cannot be canceled" >&2; exit 1 ;;
*"nightshift cancel"*) cat >/dev/null ;;
*"task add"*) echo 'queued task #7 in example/app: x' ;;
*"SELECT state"*) echo "$TASK_STATE" ;;
*" logs "*) printf '%s\n' "$DEV_LOGS" ;;
esac
`
	r := newUpgradeRepo(t)
	r.write(r.bin, "docker", stub)
	stale := `{"level":"ERROR","msg":"conductor: advance failed","tenant":"example-team","task":16,"error":"github app: 404"}`
	out, calls, err := r.runWith("DEV_LOGS="+stale, "--check-only")
	if err != nil {
		t.Fatalf("a leftover task's errors stopped the check: %v\n%s", err, out)
	}
	cancel5 := strings.Index(calls, "nightshift cancel --tenant example-solo 5")
	doctor := strings.Index(calls, "nightshift doctor")
	if cancel5 < 0 || !strings.Contains(calls, "nightshift cancel --tenant example-solo 6") || doctor < cancel5 {
		t.Errorf("earlier check tasks were not canceled before the checks:\n%s", calls)
	}
	if strings.Contains(calls, "cancel --tenant example-team") || strings.Contains(calls, " 16\n") {
		t.Errorf("a task that is not a check task was canceled:\n%s", calls)
	}
	if !strings.Contains(out, "earlier sandbox task #6 was not canceled") || !strings.Contains(out, "leaves out: 16, 17") {
		t.Errorf("a refused cancel or the left-out tasks are not named:\n%s", out)
	}
	if !strings.Contains(calls, "state NOT IN ('ready', 'merging')") || !strings.Contains(calls, "title LIKE 'journey %'") {
		t.Errorf("the check tasks must leave the merge train's tasks alone and take journey tasks:\n%s", calls)
	}
	// Task 161 is not a leftover, though its id starts with one: its error still stops the check.
	r = newUpgradeRepo(t)
	r.write(r.bin, "docker", stub)
	fresh := `{"level":"ERROR","msg":"conductor: advance failed","tenant":"example-solo","task":161,"error":"boom"}`
	if out, _, err := r.runWith("DEV_LOGS="+stale+"\n"+fresh, "--check-only"); err == nil || !strings.Contains(out, `"task":161`) {
		t.Errorf("an error of this run's task was left out: %v\n%s", err, out)
	}
}

// The journeys run on the sandbox tenant after its task released, named by the commit, and a
// finding stops the upgrade before anything is tagged.
func TestTheJourneysRunBeforeTheTagAndStopItOnAFinding(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	out, calls, err := r.run("--check-only")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	short := strings.TrimSpace(r.git("rev-parse", "--short=7", "origin/main"))
	// The tag is the commit and the run's time, so a rerun on the same commit asks for a new change.
	journeys := strings.Index(calls, "nightshift eval journeys --tenant example-solo --tag "+short+"-")
	if journeys < 0 || journeys < strings.Index(calls, "SELECT state") || journeys > strings.Index(calls, "restore-test.sh") {
		t.Fatalf("the journeys must run after the sandbox task and before the backup checks:\n%s", calls)
	}
	r = newUpgradeRepo(t)
	out, calls, err = r.runWith("JOURNEYS_EXIT=1")
	if err == nil || !strings.Contains(out, "the journeys on example-solo found defects") {
		t.Fatalf("a finding must stop the upgrade: %v\n%s", err, out)
	}
	if strings.Contains(calls, "stable up") || strings.TrimSpace(r.git("tag")) != "" {
		t.Errorf("a failed journey upgraded:\n%s", calls)
	}
	// Ctrl-C reaches docker compose too, which ends with the signal's status before the trap runs
	// (live round of 2026-12-09, J14): that is an interrupt, not a finding.
	r = newUpgradeRepo(t)
	out, _, err = r.runWith("JOURNEYS_EXIT=130")
	if err == nil || strings.Contains(out, "found defects") || !strings.Contains(out, "interrupted during the journeys on example-solo; nothing was tagged") {
		t.Errorf("an interrupted journey run must say so: %v\n%s", err, out)
	}
}

// Regression (Mac upgrade, 2026-12-03): a TERM during the journeys did nothing until they ended,
// because bash runs a trap only after its foreground child exits. The script now stops the
// journeys at once, and its cleanup still wakes the stable worker. Live round of 2026-12-09 (J14):
// an interrupt there ended with "the journeys found defects"; it now says it was interrupted.
func TestATermDuringTheJourneysStopsThemAtOnce(t *testing.T) {
	t.Parallel()
	interruptJourneys(t, syscall.SIGTERM, "")
}

// One subscription session at a time: when the interrupted development stack will not stop, the
// stable worker stays paused and the operator is told (review of #680).
func TestAnInterruptedStackThatWillNotStopKeepsTheStableWorkerPaused(t *testing.T) {
	t.Parallel()
	interruptJourneys(t, syscall.SIGTERM, "DEV_STUCK=1")
}

func interruptJourneys(t *testing.T, sig syscall.Signal, stuck string) {
	t.Helper()
	r := newUpgradeRepo(t)
	var out strings.Builder
	cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(r.dir, "deploy/upgrade.sh"), "--check-only")                              //nolint:gosec // the script under test
	cmd.Env = append(os.Environ(), "NIGHTSHIFT_STABLE_HOME="+r.bin, "PATH="+r.bin+":"+os.Getenv("PATH"), "CALLS="+r.log, "JOURNEYS_HANG=1", //nolint:forbidigo // the stand-ins first
		stuck, "LEFT_PREVIEWS=nscheck-example-solo-9 ns-example-solo-3", "DRILL_EXIT=0", "UP_EXIT=0", "TASK_STATE=released", "NIGHTSHIFT_CHECK_POLL_SECONDS=0", "NIGHTSHIFT_CHECK_SETTLE_SECONDS=0",
		"NIGHTSHIFT_DEPLOY_DIR=", "NIGHTSHIFT_CHECK_DEPLOY_DIR=", "NIGHTSHIFT_CHECK_PREVIEW_SUBNET=", "NIGHTSHIFT_DRILL_PREVIEW_SUBNET=", "NIGHTSHIFT_CHECK_TENANT=", "NIGHTSHIFT_RESTART=")
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		calls, _ := os.ReadFile(r.log)
		if strings.Contains(string(calls), "journeys started") {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatalf("the journeys never started:\n%s", calls)
		}
		time.Sleep(50 * time.Millisecond)
	}
	start := time.Now()
	if err := cmd.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	err := cmd.Wait()
	calls, _ := os.ReadFile(r.log)
	if took := time.Since(start); took > 20*time.Second {
		t.Fatalf("the script ended %s after %v:\n%s\n%s", took, sig, out.String(), calls)
	}
	if code := cmd.ProcessState.ExitCode(); code != 130 {
		t.Errorf("exit code %d, want 130 (%v)\n%s", code, err, out.String())
	}
	if stuck != "" {
		if strings.Contains(string(calls), "stable compose start worker") || !strings.Contains(out.String(), "did not stop; stop it, then: scripts/stable.sh compose up -d --force-recreate worker") {
			t.Fatalf("the stable worker must stay paused while the development stack may still run:\n%s\n%s", out.String(), calls)
		}
		return
	}
	if !strings.Contains(string(calls), "journeys stopped") || !strings.Contains(string(calls), "stable compose start worker") {
		t.Fatalf("exit %v; the journeys were not stopped or the stable worker not woken:\n%s", err, calls)
	}
	// Live round of 2026-12-09: an interrupted run left stopped containers, their networks and a
	// running preview, and the next upgrade's drill found no free address pool. After the
	// interrupt the stack and its previews are removed; the stable instance's previews stay.
	// The run's first step removes the preview once and the interrupt once more. The order against
	// "journeys stopped" is not checked: the stand-in writes that line after the script has gone on.
	if strings.Count(string(calls), "-p nscheck-example-solo-9 down -v") != 2 || !strings.Contains(string(calls), "--profile deploy down --remove-orphans") || strings.Contains(string(calls), "-p ns-example-solo-3 down") {
		t.Errorf("after the interrupt the development stack and its previews are not removed, or another stack's preview is:\n%s", calls)
	}
	if text := out.String(); strings.Contains(text, "found defects") || !strings.Contains(text, "interrupted during the journeys on example-solo; nothing was tagged") {
		t.Errorf("an interrupt must say so, not report defects:\n%s", text)
	}
}

// When the running release and the checked commit both hold the subscription lock, the stable
// worker keeps working during the check (ADR 0036).
func TestWithASharedSessionTheStableWorkerKeepsWorking(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		mounts string
		file   bool
		shares bool
	}{
		"both":                {"nightshift-sublease:/run/nightshift/sublease ", true, true},
		"stable lacks it":     {"work:/work ", true, false},
		"the commit lacks it": {"nightshift-sublease:/run/nightshift/sublease ", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newUpgradeRepo(t)
			if c.file {
				r.write(r.dir, "deploy/docker-compose.sublease.yml", "services: {}\n")
				r.git("add", "deploy/docker-compose.sublease.yml")
				r.git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "lease")
				r.git("fetch", "-q", "origin")
			}
			out, calls, err := r.runWith("WORKER_MOUNTS="+c.mounts, "--check-only")
			if err != nil {
				t.Fatalf("%v: %s\n%s", err, out, calls)
			}
			paused := strings.Contains(calls, "stable compose stop worker")
			if paused == c.shares || strings.Contains(out, "keeps working") != c.shares {
				t.Fatalf("shares %v, paused %v:\n%s\n%s", c.shares, paused, out, calls)
			}
			if c.file && !strings.Contains(calls, "docker volume create nightshift-sublease") {
				t.Errorf("the lock volume was not created:\n%s", calls)
			}
		})
	}
}

// Regression (DG3 live check, 2026-12-21): with the stable instance down the upgrade printed
// "pause the stable worker", then failed with "cannot read the stable book". It now says so
// before anything starts.
func TestAStableInstanceThatIsDownStopsBeforeAnythingStarts(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	out, calls, err := r.runWith("STABLE_DOWN=yes", "--check-only")
	if err == nil || !strings.Contains(out, "the stable instance is not running") || !strings.Contains(out, "scripts/stable.sh compose up -d") {
		t.Fatalf("err = %v, out:\n%s", err, out)
	}
	if strings.Contains(out, "pause the stable worker") || strings.Contains(calls, "drill") || strings.Contains(calls, "stable compose stop worker") {
		t.Errorf("the check started with the stable instance down:\n%s\n%s", out, calls)
	}
}

// The scripts run from this checkout, so a checkout older than the commit to install is refused
// before anything starts (Mac upgrade 2026-12-04: the release was built without its version).
func TestAnOlderCheckoutIsRefused(t *testing.T) {
	t.Parallel()
	r := newUpgradeRepo(t)
	r.write(r.dir, "scripts/new.sh", "")
	r.git("add", "scripts/new.sh")
	r.git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "newer")
	r.git("fetch", "-q", "origin")
	r.git("checkout", "-q", "--detach", "HEAD~1") // main, and so origin/main, stays newer
	out, calls, err := r.run("--check-only")
	if err == nil || !strings.Contains(out, "is older than") || strings.Contains(calls, "drill") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}
