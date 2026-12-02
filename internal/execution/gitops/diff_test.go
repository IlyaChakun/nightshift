package gitops_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/execution/gitops"
)

// The patch must apply as it is: a last hunk whose last context line is blank, or ends in
// spaces, used to lose that line to a trimmed output, and git apply refused the patch as
// corrupt while the conductor retried it forever (live task, 2026-11-29).
func TestDiffKeepsTheLastContextLineOfThePatch(t *testing.T) {
	cases := map[string]struct{ before, after string }{
		"blank last line":           {"a\nb\nc\n\n", "A\nb\nc\n\n"},
		"trailing spaces last line": {"a\nb\nc\nd  \n", "A\nb\nc\nd  \n"},
		"two blank last lines":      {"a\nb\n\n\n", "A\nb\n\n\n"},
		"change at the very end":    {"a\nb\nc\n", "a\nb\nc\n\n"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) { checkDiffApplies(t, tc.before, tc.after) })
	}
}

func checkDiffApplies(t *testing.T, before, after string) {
	t.Helper()
	dir := t.TempDir()
	git := func(d, stdin string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // G204: fixed git commands of the test
		cmd.Dir = d
		cmd.Stdin = strings.NewReader(stdin)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, //nolint:forbidigo // git must be found
			"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	work := filepath.Join(dir, "work")
	file := filepath.Join(work, "doc.md")
	if err := os.MkdirAll(work, 0o750); err != nil {
		t.Fatal(err)
	}
	git(work, "", "init", "-q", "-b", "main")
	if err := os.WriteFile(file, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	git(work, "", "add", "doc.md")
	git(work, "", "commit", "-q", "-m", "init")
	base := strings.TrimSpace(git(work, "", "rev-parse", "HEAD"))
	if err := os.WriteFile(file, []byte(after), 0o600); err != nil {
		t.Fatal(err)
	}
	patch, err := (&gitops.Git{Dir: dir}).Diff(t.Context(), work, base)
	if err != nil {
		t.Fatal(err)
	}
	if want := git(work, "", "diff", "--cached", "--binary", "--no-ext-diff", base); string(patch) != want {
		t.Fatalf("Diff changed git's bytes:\n%q\nwant\n%q", patch, want)
	}
	git(work, "", "reset", "-q", "--hard", base)
	git(work, string(patch), "apply", "--check", "-") // fails the test with git's message
}

// Regression (market-brain, 2026-12-02): a kept round's patch, applied on the base, comes back
// whole in the next round's Diff together with the new work, so one push carries both.
func TestAppliedKeptWorkIsPartOfTheNextDiff(t *testing.T) {
	dir := t.TempDir()
	git := func(d string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // G204: fixed git commands of the test
		cmd.Dir = d
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, //nolint:forbidigo // git must be found
			"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o750); err != nil {
		t.Fatal(err)
	}
	git(work, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(work, "add", "-A")
	git(work, "commit", "-q", "-m", "init")
	base := strings.TrimSpace(git(work, "rev-parse", "HEAD"))
	g := &gitops.Git{Dir: dir}
	if err := os.WriteFile(filepath.Join(work, "kept.txt"), []byte("first round\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	kept, err := g.Diff(t.Context(), work, base)
	if err != nil {
		t.Fatal(err)
	}
	git(work, "reset", "-q", "--hard", base)
	git(work, "clean", "-qfd")
	if err := g.Apply(t.Context(), work, kept); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "new.txt"), []byte("second round\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	both, err := g.Diff(t.Context(), work, base)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(both), "+first round") || !strings.Contains(string(both), "+second round") {
		t.Fatalf("the next diff lacks a round:\n%s", both)
	}
}
