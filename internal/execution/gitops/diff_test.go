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
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			gitIn := func(d string, args ...string) string {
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
			gitIn(work, "init", "-q", "-b", "main")
			file := filepath.Join(work, "doc.md")
			if err := os.WriteFile(file, []byte(tc.before), 0o600); err != nil {
				t.Fatal(err)
			}
			gitIn(work, "add", "doc.md")
			gitIn(work, "commit", "-q", "-m", "init")
			base := strings.TrimSpace(gitIn(work, "rev-parse", "HEAD"))
			if err := os.WriteFile(file, []byte(tc.after), 0o600); err != nil {
				t.Fatal(err)
			}
			patch, err := (&gitops.Git{Dir: dir}).Diff(t.Context(), work, base)
			if err != nil {
				t.Fatal(err)
			}
			want := gitIn(work, "diff", "--cached", "--binary", "--no-ext-diff", base)
			if string(patch) != want {
				t.Fatalf("Diff changed git's bytes:\n%q\nwant\n%q", patch, want)
			}
			gitIn(work, "reset", "-q", "--hard", base)
			apply := exec.CommandContext(t.Context(), "git", "apply", "--check", "-") //nolint:gosec // G204: fixed git command of the test
			apply.Dir = work
			apply.Stdin = strings.NewReader(string(patch))
			if out, err := apply.CombinedOutput(); err != nil {
				t.Fatalf("the patch does not apply on its base: %v: %s", err, out)
			}
		})
	}
}
