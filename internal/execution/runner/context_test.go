package runner_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ilyachakun/nightshift/internal/execution/harness"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRoleContextIsAssembled checks the system file and the skills directory the agent gets,
// and that nothing is left in the temporary directory afterwards.
func TestRoleContextIsAssembled(t *testing.T) {
	t.Parallel()
	var req harness.RunRequest
	var system, skill string
	var mode os.FileMode
	r, q := fixture(t, agent{out: `{}`, peek: func(rr harness.RunRequest) {
		req = rr
		if info, err := os.Stat(filepath.Dir(rr.SystemFile)); err == nil {
			mode = info.Mode().Perm()
		}
		b, _ := os.ReadFile(rr.SystemFile)
		system = string(b)
		b, _ = os.ReadFile(filepath.Join(rr.AddDirs[0], ".claude", "skills", "own-audit", "SKILL.md"))
		skill = string(b)
	}})
	r.RolesDir, r.SkillsDir = t.TempDir(), t.TempDir()
	write(t, filepath.Join(r.RolesDir, "builder.md"), "# Builder\nWrite tests first.\n")
	write(t, filepath.Join(r.SkillsDir, "own", "audit", "SKILL.md"), "audit skill")
	q.next.Job.Instructions = []string{"a.txt"} // the fixture repository has this file
	q.next.Job.Checklist = []string{"wrap errors with context", "no\nnewline"}
	q.next.Job.Skills = []string{"own/audit"}

	if _, err := r.RunOne(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Builder\nWrite tests first.", "# Project instructions\n\n## a.txt\n\none", "- wrap errors with context", "- no newline"} {
		if !strings.Contains(system, want) {
			t.Errorf("system file lacks %q:\n%s", want, system)
		}
	}
	if mode != 0o755 {
		t.Errorf("the agent user cannot read the job directory: %v", mode)
	}
	if !req.ProjectInstructions {
		t.Error("the harness was not told the project instructions are appended")
	}
	if skill != "audit skill" {
		t.Errorf("skill: %q", skill)
	}
	if !strings.HasSuffix(req.Prompt, "Skills you can use: own/audit.") || !strings.HasPrefix(req.Prompt, "add a feature") {
		t.Errorf("prompt: %q", req.Prompt)
	}
	if _, err := os.Stat(req.SystemFile); !os.IsNotExist(err) {
		t.Errorf("the job directory was not removed: %v", err)
	}
}

func TestRoleContextFailsClosed(t *testing.T) {
	t.Parallel()
	for name, job := range map[string]func(*testing.T, *jobs){
		"instruction escapes": func(_ *testing.T, q *jobs) { q.next.Job.Instructions = []string{"../../etc/passwd"} },
		"bad skill id":        func(_ *testing.T, q *jobs) { q.next.Job.Skills = []string{"../x/y"} },
		"unknown skill":       func(_ *testing.T, q *jobs) { q.next.Job.Skills = []string{"own/missing"} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, q := fixture(t, agent{out: `{}`})
			r.SkillsDir = t.TempDir()
			job(t, q)
			if _, err := r.RunOne(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(q.completed) != 1 || q.completed[0].ExitReason != "error" {
				t.Fatalf("complete: %+v", q.completed)
			}
		})
	}
}

// Regression (plan item N25, 2026-12-03): project.yaml on main listed docs/how-we-work.md, the
// resumed Builder job started from an older commit without it, and every job died at once. A
// listed file the checkout lacks is now skipped with a warning; the others still reach the agent.
func TestMissingInstructionFileIsSkipped(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		files   []string
		appends bool
	}{
		"one of two missing": {[]string{"a.txt", "docs/how-we-work.md"}, true},
		"all missing":        {[]string{"docs/how-we-work.md"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			req, system, logged := runWithInstructions(t, tc.files)
			if !strings.Contains(logged, "project instruction file skipped") || !strings.Contains(logged, "path=docs/how-we-work.md") || !strings.Contains(logged, "task=3") {
				t.Errorf("no warning names the skipped file and the task:\n%s", logged)
			}
			if req.ProjectInstructions != tc.appends {
				t.Errorf("the harness was told project instructions are appended: %v, want %v", req.ProjectInstructions, tc.appends)
			}
			if tc.appends != strings.Contains(system, "## a.txt\n\none") || strings.Contains(system, "how-we-work") {
				t.Errorf("system file:\n%s", system)
			}
		})
	}
}

// runWithInstructions runs one job that lists files as project instructions and returns what the
// harness got, the system file and the runner's log; the job must end done.
func runWithInstructions(t *testing.T, files []string) (req harness.RunRequest, system, logged string) {
	t.Helper()
	r, q := fixture(t, agent{out: `{}`, peek: func(rr harness.RunRequest) {
		req = rr
		if rr.SystemFile != "" {
			b, _ := os.ReadFile(rr.SystemFile)
			system = string(b)
		}
	}})
	var log lockedBuffer
	r.Log = slog.New(slog.NewTextHandler(&log, nil))
	q.next.Job.Instructions = files
	if _, err := r.RunOne(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(q.completed) != 1 || q.completed[0].ExitReason != "done" {
		t.Fatalf("complete: %+v", q.completed)
	}
	return req, system, log.String()
}

// The Builder role lists external skills that nothing vendors yet; the first real task failed
// on them.
func TestUnsyncedExternalSkillIsSkipped(t *testing.T) {
	t.Parallel()
	var req harness.RunRequest
	r, q := fixture(t, agent{out: `{}`, peek: func(rr harness.RunRequest) { req = rr }})
	r.SkillsDir = t.TempDir()
	q.next.Job.Skills = []string{"obra/test-driven-development"}
	if _, err := r.RunOne(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(q.completed) != 1 || q.completed[0].ExitReason != "done" {
		t.Fatalf("complete: %+v", q.completed)
	}
	if len(req.AddDirs) != 0 || strings.Contains(req.Prompt, "obra/") {
		t.Errorf("a skipped skill reached the agent: %v %q", req.AddDirs, req.Prompt)
	}
}

// TestAgentCanReadTheStandards: the checklist points to pages under the standards directory, so
// the agent gets that directory as an extra one (read-only by its file modes in the image).
func TestAgentCanReadTheStandards(t *testing.T) {
	t.Parallel()
	var req harness.RunRequest
	r, _ := fixture(t, agent{out: `{}`, peek: func(rr harness.RunRequest) { req = rr }})
	r.StandardsDir = t.TempDir()
	if _, err := r.RunOne(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(req.AddDirs, r.StandardsDir) {
		t.Errorf("got extra directories %v, want the standards directory %s", req.AddDirs, r.StandardsDir)
	}
}

// TestMissingStandardsDirIsNotOffered: a worker started without the directory (a local run)
// gives the agent no path that does not exist.
func TestMissingStandardsDirIsNotOffered(t *testing.T) {
	t.Parallel()
	var req harness.RunRequest
	r, _ := fixture(t, agent{out: `{}`, peek: func(rr harness.RunRequest) { req = rr }})
	r.StandardsDir = filepath.Join(t.TempDir(), "missing")
	if _, err := r.RunOne(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(req.AddDirs) != 0 {
		t.Errorf("got extra directories %v, want none", req.AddDirs)
	}
}

// lockedBuffer collects log output that the runner's goroutines may write at once.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
