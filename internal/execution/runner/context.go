package runner

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// maxInstructions caps one instruction file; AGENTS.md is meant to be an index of ~100 lines.
const maxInstructions = 64 << 10

var skillID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[a-z0-9][a-z0-9-]*$`)

// Context is what the runner gives a role besides the task prompt (design section 12):
// one system file and a directory of skills, the same for every harness.
type Context struct {
	SystemFile string   // role instructions, project instructions and the L0 checklist
	SkillsDir  string   // contains .claude/skills/<set>-<name>/ for each selected skill
	Skills     []string // ids, to be listed in the prompt
	Dir        string   // the job's scratch directory; remove it when the job ends
	// ProjectInstructions is true when at least one project instruction file went into SystemFile.
	ProjectInstructions bool
}

// buildContext assembles the context of a job in a new temporary directory. Role
// instructions come from <RolesDir>/<role>.md (optional), project instructions from the
// worktree, skills from <SkillsDir>. The caller removes Context.Dir.
func (r *Runner) buildContext(job jobsapi.Job, workspace string) (Context, error) {
	dir, err := os.MkdirTemp("", "nightshift-job-")
	if err != nil {
		return Context{}, fmt.Errorf("runner: %w", err)
	}
	c := Context{Dir: dir}
	// MkdirTemp makes the directory private to the runner; the agent user has to read it.
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // it holds instructions and skills, no secrets
		_ = os.RemoveAll(dir)
		return Context{}, fmt.Errorf("runner: %w", err)
	}
	if err := r.fill(&c, job, workspace); err != nil {
		_ = os.RemoveAll(dir)
		return Context{}, err
	}
	return c, nil
}

func (r *Runner) fill(c *Context, job jobsapi.Job, workspace string) error {
	var b strings.Builder
	role, err := r.roleInstructions(job.Role)
	if err != nil {
		return err
	}
	b.WriteString(role)
	project, missing, err := projectInstructions(job.Instructions, workspace)
	if err != nil {
		return err
	}
	for _, p := range missing {
		// project.yaml may list a file the job's commit does not have yet, as when a resumed
		// task starts from an older commit (plan item N25, 2026-12-03): the job runs without it.
		r.log().Warn("project instruction file skipped: it is not in this checkout", "path", p, "task", job.TaskID, "role", job.Role)
	}
	c.ProjectInstructions = len(missing) < len(job.Instructions)
	b.WriteString(project)
	b.WriteString(checklist(job.Checklist))
	if b.Len() > 0 {
		c.SystemFile = filepath.Join(c.Dir, "system.md")
		if err := os.WriteFile(c.SystemFile, []byte(b.String()), 0o644); err != nil { //nolint:gosec // the agent user must read it; it holds no secrets
			return fmt.Errorf("runner: %w", err)
		}
	}
	ids := job.Skills
	for _, id := range r.dependencySkills(job.Role, workspace) {
		if !slices.Contains(ids, id) {
			ids = append(slices.Clone(ids), id)
		}
	}
	if len(ids) > 0 {
		skills := filepath.Join(c.Dir, "skills")
		for _, id := range ids {
			if r.notSynced(id) {
				// External skills arrive with `nightshift skills sync` (design section 12);
				// until then a role runs without them, as it does without a missing stack tool.
				r.log().Warn("external skill skipped: it is not in skills/vendor", "skill", id)
				continue
			}
			if err := r.stageSkill(skills, id); err != nil {
				return err
			}
			c.SkillsDir, c.Skills = skills, append(c.Skills, id)
		}
	}
	return nil
}

// roleInstructions reads <RolesDir>/<role>.md; a role without a file has none.
func (r *Runner) roleInstructions(role string) (string, error) {
	if r.RolesDir == "" || !safeSegment(role) {
		return "", nil
	}
	text, err := os.ReadFile(filepath.Join(r.RolesDir, role+".md")) //nolint:gosec // G304: role passed safeSegment
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("runner: role instructions: %w", err)
	}
	return strings.TrimSpace(string(text)) + "\n\n", nil
}

// projectInstructions reads the project's own instruction files from the worktree. A file the
// worktree does not have is returned in missing and left out; any other failure, such as a path
// that leaves the worktree, is an error.
func projectInstructions(paths []string, workspace string) (text string, missing []string, err error) {
	if len(paths) == 0 {
		return "", nil, nil
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "", nil, fmt.Errorf("runner: %w", err)
	}
	defer func() { _ = root.Close() }()
	var b strings.Builder
	for _, p := range paths {
		body, err := readInRoot(root, p)
		if errors.Is(err, os.ErrNotExist) {
			missing = append(missing, p)
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("runner: project instructions %s: %w", p, err)
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", p, strings.TrimSpace(body))
	}
	if b.Len() == 0 {
		return "", missing, nil
	}
	return "# Project instructions\n\n" + b.String(), missing, nil
}

func checklist(items []string) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("# Checklist for this task\n\n")
	for _, item := range items {
		b.WriteString("- " + strings.ReplaceAll(item, "\n", " ") + "\n")
	}
	return b.String()
}

// readInRoot reads a file inside root; a path or a symlink that leaves it is an error.
func readInRoot(root *os.Root, path string) (string, error) {
	f, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxInstructions+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxInstructions {
		return "", fmt.Errorf("longer than %d bytes", maxInstructions)
	}
	return string(data), nil
}

// notSynced reports a well-formed external skill that has no directory yet. Own skills ship
// with the factory, so a missing one is an error.
func (r *Runner) notSynced(id string) bool {
	set, name, _ := strings.Cut(id, "/")
	if !skillID.MatchString(id) || set == "own" {
		return false
	}
	_, err := os.Stat(filepath.Join(r.SkillsDir, "vendor", set, name))
	return errors.Is(err, os.ErrNotExist)
}

// stageSkill copies one skill to <dir>/.claude/skills/<set>-<name>, where bare mode looks
// for skills. Own skills live in <SkillsDir>/own, the rest in <SkillsDir>/vendor.
func (r *Runner) stageSkill(dir, id string) error {
	if !skillID.MatchString(id) {
		return fmt.Errorf("runner: bad skill id %q", id)
	}
	set, name, _ := strings.Cut(id, "/")
	src := filepath.Join(r.SkillsDir, "vendor", set, name)
	if set == "own" {
		src = filepath.Join(r.SkillsDir, "own", name)
	}
	dst := filepath.Join(dir, ".claude", "skills", set+"-"+name)
	if err := os.MkdirAll(dst, 0o755); err != nil { //nolint:gosec // the agent user must read the skills
		return fmt.Errorf("runner: %w", err)
	}
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		return fmt.Errorf("runner: skill %s: %w", id, err)
	}
	return nil
}

// promptWithSkills lists the skills in the prompt, because bare mode does not tell the model
// which skills exist.
func promptWithSkills(prompt string, skills []string) string {
	if len(skills) == 0 {
		return prompt
	}
	return prompt + "\n\nSkills you can use: " + strings.Join(skills, ", ") + "."
}
