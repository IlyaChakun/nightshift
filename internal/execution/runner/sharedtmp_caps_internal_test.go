package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// sharedTmpDir names, for the copy of the test binary with the worker's capabilities, the
// shared temporary directory the parent planted files in.
const sharedTmpDir = "NIGHTSHIFT_TEST_SHARED_TMP"

// T6 (plan M3): after a job the runner removes what the agent user left in the worker's shared
// /tmp, a read-only directory included, so the next job, maybe another tenant's, cannot read it;
// entries of other users stay. It runs with the worker's capabilities, SETUID and SETGID only, in a
// sticky directory like /tmp. The parent, as root, plants the files and checks the result.
func TestTheAgentsFilesInTheSharedTmpGoWithTheWorkersCapabilities(t *testing.T) {
	if dir := os.Getenv(sharedTmpDir); os.Getenv(capsChild) == "1" && dir != "" { //nolint:forbidigo // a test marker, not a setting
		r := &Runner{AgentUID: 20001, AgentGID: 20001, SharedTmp: dir}
		r.clearSharedTmp(t.Context())
		return
	}
	_, required := os.LookupEnv(capsRequired) //nolint:forbidigo // a test marker, not a setting
	setpriv, err := exec.LookPath("setpriv")
	if os.Geteuid() != 0 || err != nil {
		if required {
			t.Fatalf("%s is set, but the test needs root and setpriv (euid %d, %v)", capsRequired, os.Geteuid(), err)
		}
		t.Skip("needs root and setpriv to plant files of the agent user and drop to the worker's capabilities")
	}
	shared, left, file, mine := plantSharedTmp(t)
	cmd := exec.CommandContext(t.Context(), setpriv, "--bounding-set", "-all,+setuid,+setgid", "--inh-caps", "-all", //nolint:gosec // the test binary itself
		os.Args[0], "-test.run=^TestTheAgentsFilesInTheSharedTmpGoWithTheWorkersCapabilities$", "-test.count=1", "-test.v")
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", capsChild + "=1", sharedTmpDir + "=" + shared}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("with the worker's capabilities: %v\n%s", err, out)
	}
	for _, p := range []string{left, file} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still in the shared tmp (%v)", p, err)
		}
	}
	if _, err := os.Lstat(mine); err != nil {
		t.Errorf("the runner's own file went too: %v", err)
	}
}

// plantSharedTmp makes a sticky directory like /tmp with two entries of the agent user, one a
// directory it made read-only, and one entry of the runner's own.
func plantSharedTmp(t *testing.T) (shared, left, file, mine string) {
	t.Helper()
	const agent = 20001
	var err error
	shared, err = os.MkdirTemp("", "nightshift-shared-tmp-") //nolint:usetesting // t.TempDir is private to root, the agent user must reach it as it reaches /tmp
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shared) })
	if err := os.Chmod(shared, 0o777|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	left = filepath.Join(shared, "left-by-the-agent")
	locked := filepath.Join(left, "locked")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "secret"), []byte("tenant A"), 0o600); err != nil {
		t.Fatal(err)
	}
	file = filepath.Join(shared, "agent-file")
	if err := os.WriteFile(file, []byte("tenant A"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{left, locked, filepath.Join(locked, "secret"), file} {
		if err := os.Lchown(p, agent, agent); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(locked, 0o500); err != nil { //nolint:gosec // a directory the agent made read-only
		t.Fatal(err)
	}
	mine = filepath.Join(shared, "runner-file")
	if err := os.WriteFile(mine, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return shared, left, file, mine
}
