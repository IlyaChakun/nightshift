package fake

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/execution/harness"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/golden"
	"github.com/ilyachakun/nightshift/schemas"
)

const happyPath = "../../../../testdata/scenarios/happy-path.yaml"

func schema(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := fs.ReadFile(schemas.FS(), name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestReplayHappyPath replays every agent step through the validating
// wrapper and compares the outputs with a golden file.
func TestReplayHappyPath(t *testing.T) {
	t.Parallel()
	f, err := Load(happyPath)
	if err != nil {
		t.Fatal(err)
	}
	h := harness.Validating{Next: f}
	workspace := t.TempDir()
	turns := []struct{ role, schema string }{
		{"lead", "spec.json"},
		{"builder", "builder-result.json"},
		{"verifier", "verdict.json"},
	}
	var log bytes.Buffer
	for _, turn := range turns {
		res, err := h.Run(t.Context(), harness.RunRequest{
			Role:         harness.RoleConfig{Name: turn.role},
			Workspace:    workspace,
			OutputSchema: schema(t, turn.schema),
		})
		if err != nil {
			t.Fatalf("%s: %v", turn.role, err)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, res.Output); err != nil {
			t.Fatal(err)
		}
		log.WriteString(turn.role + " " + res.SessionID + " " + compact.String() + "\n")
	}
	golden.Assert(t, "../../../../testdata/golden/fake-happy-path.txt", log.Bytes())

	if _, err := os.Stat(filepath.Join(workspace, PatchFile)); err != nil {
		t.Errorf("builder patch not written: %v", err)
	}
	if n := f.Remaining(); n != 0 {
		t.Errorf("Remaining() = %d, want 0", n)
	}
	if _, err := f.Run(t.Context(), harness.RunRequest{Role: harness.RoleConfig{Name: "lead"}}); !errors.Is(err, ErrNoMoreSteps) {
		t.Errorf("extra run: err = %v, want ErrNoMoreSteps", err)
	}
}

func TestWrongRoleDoesNotConsumeStep(t *testing.T) {
	t.Parallel()
	f, err := Load(happyPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Run(t.Context(), harness.RunRequest{Role: harness.RoleConfig{Name: "builder"}})
	if !errors.Is(err, ErrWrongRole) {
		t.Fatalf("err = %v, want ErrWrongRole", err)
	}
	if n := f.Remaining(); n != 3 {
		t.Errorf("Remaining() = %d, want 3", n)
	}
}

func TestCanceledContext(t *testing.T) {
	t.Parallel()
	f, err := Load(happyPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.Run(ctx, harness.RunRequest{Role: harness.RoleConfig{Name: "lead"}}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestLoadErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("steps: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(dir, "missing.yaml"), bad} {
		if _, err := Load(path); err == nil {
			t.Errorf("Load(%s) succeeded, want an error", filepath.Base(path))
		}
	}
}

// The worker runs the harness as root without the power to write into another user's directory,
// and git as the agent user: with an agent user the patch is written as that user. Only root can
// run the test.
func TestPatchIsWrittenAsTheAgentUser(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root to become another user")
	}
	t.Parallel()
	f, err := Load(happyPath)
	if err != nil {
		t.Fatal(err)
	}
	f.AgentUID, f.AgentGID = 20001, 20001
	workspace := t.TempDir()
	if err := os.Chown(workspace, 20001, 20001); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{workspace, filepath.Dir(workspace)} { // the agent must reach the workspace
		if err := os.Chmod(d, 0o755); err != nil { //nolint:gosec // a checkout's usual mode
			t.Fatal(err)
		}
	}
	for _, role := range []string{"lead", "builder"} {
		if _, err := f.Run(t.Context(), harness.RunRequest{Role: harness.RoleConfig{Name: role}, Workspace: workspace}); err != nil {
			t.Fatal(err)
		}
	}
	file, err := os.Stat(filepath.Join(workspace, PatchFile))
	if err != nil {
		t.Fatal(err)
	}
	if p := file.Sys().(*syscall.Stat_t); p.Uid != 20001 || p.Gid != 20001 {
		t.Fatalf("the patch belongs to %d:%d, want 20001:20001", p.Uid, p.Gid)
	}
}

// TestDelayHonoursCancelAndKeepsTheStep: a delayed turn that is canceled ends at once and the
// step stays for the retry; an uncanceled one answers after the delay.
func TestDelayHonoursCancelAndKeepsTheStep(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	if err := os.WriteFile(path, []byte("steps:\n  - agent: { role: builder, delay: 150ms, result: { status: done } }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	req := harness.RunRequest{Role: harness.RoleConfig{Name: "builder"}}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := f.Run(ctx, req); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("canceled run: got %v, want deadline exceeded", err)
	}
	if f.Remaining() != 1 {
		t.Fatalf("a canceled turn consumed its step: %d left", f.Remaining())
	}
	start := time.Now()
	if _, err := f.Run(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 150*time.Millisecond || f.Remaining() != 0 {
		t.Fatalf("the turn answered after %v, %d steps left", time.Since(start), f.Remaining())
	}
}

// TestApplyWritesTheFilesAndRemovesThePatch: a step with `apply` leaves the patch's files in the
// workspace and no patch file, so the checkout's diff is the change itself.
func TestApplyWritesTheFilesAndRemovesThePatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	patch := "diff --git a/LEARNINGS.md b/LEARNINGS.md\nnew file mode 100644\nindex 0000000..9e4a994\n--- /dev/null\n+++ b/LEARNINGS.md\n@@ -0,0 +1 @@\n+x\n"
	if err := os.WriteFile(filepath.Join(dir, "p.patch"), []byte(patch), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "s.yaml")
	if err := os.WriteFile(path, []byte("steps:\n  - agent: { role: builder, patch: p.patch, apply: true, result: { status: done } }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	initCmd := exec.CommandContext(t.Context(), "git", "-C", ws, "init", "-q") //nolint:gosec // a temp directory of this test
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	if _, err := f.Run(t.Context(), harness.RunRequest{Role: harness.RoleConfig{Name: "builder"}, Workspace: ws}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ws, "LEARNINGS.md")); err != nil {
		t.Fatalf("the patch's file is missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws, PatchFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the patch file is still there: %v", err)
	}
}
