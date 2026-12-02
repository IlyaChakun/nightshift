package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/ilyachakun/nightshift/internal/assurance/check"
	"github.com/ilyachakun/nightshift/internal/customization/stack"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// checkTimeout bounds the project's verify command.
const checkTimeout = 15 * time.Minute

func checkSuite(verify string, tools []check.Tool, reports []int) string {
	input := struct {
		Verify  string
		Tools   []check.Tool
		Reports []int
	}{Verify: verify, Tools: tools, Reports: reports}
	data, _ := json.Marshal(input) //nolint:errchkjson // the input contains only strings and a slice of tools
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// projectChecks returns `verify` from .nightshift/project.yaml of the fresh checkout and the
// stack packs' tools for the project's stacks. Both are empty when the project has no file or
// the runner cannot drop to the agent user. Tools whose executable the worker lacks are named
// in skipped.
func (r *Runner) projectChecks(home, workspace string) (verify string, tools []stackTool, skipped []string) {
	if home == "" {
		return "", nil, nil
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "", nil, nil
	}
	defer func() { _ = root.Close() }()
	doc, err := readInRoot(root, ".nightshift/project.yaml")
	if err != nil {
		return "", nil, nil
	}
	var p struct {
		Stack  []string `yaml:"stack"`
		Verify string   `yaml:"verify"`
	}
	if yaml.Unmarshal([]byte(doc), &p) != nil {
		return "", nil, nil
	}
	packs := r.Stacks
	if sub, err := fs.Sub(root.FS(), ".nightshift/stacks"); err == nil {
		// Project packs come from the checkout before the agent runs, and .nightshift is a
		// protected path, so the agent cannot change its own checks.
		if over, replaced, err := stack.Overlay(r.Stacks, sub); err != nil {
			r.log().Warn("project stack packs ignored", "error", err)
		} else {
			packs = over
			if len(replaced) > 0 {
				r.log().Warn("the project replaced factory stack packs, so their checks do not run", "packs", replaced)
			}
		}
	}
	for _, s := range p.Stack {
		pack := packs[s]
		found, missing := packs.ToolsWith([]string{s}, func(name string) bool { return r.hasExecutable(home, name) })
		skipped = append(skipped, missing...)
		dirs := stackDirs(root.FS(), pack.Detect, pack.DetectUnless)
		for _, t := range found {
			tools = append(tools, stackTool{Name: t.Name, Command: t.Command, Category: t.Category, stack: s, detect: pack.Detect, unless: pack.DetectUnless, baseDirs: dirs})
		}
		for _, name := range missing {
			tools = append(tools, stackTool{Name: name, stack: s, detect: pack.Detect, unless: pack.DetectUnless, baseDirs: dirs, missing: true})
		}
	}
	return p.Verify, tools, skipped
}

// stackTool is a stack pack's check with the files that say the stack is in the checkout.
type stackTool struct {
	check.Tool
	stack          string
	detect, unless []string
	// baseDirs are the directories that held the stack before the agent ran: a patch that
	// deletes the detect file does not switch the stack's checks off.
	baseDirs []string
	// missing is a tool the worker lacks: it never runs, but a stack in the checkout whose
	// tools are all missing is named as unchecked.
	missing bool
}

// ignoredDirs never hold a project of their own: they hold its dependencies or test inputs.
var ignoredDirs = []string{"node_modules", "vendor", "testdata"}

// stackDirs returns the directories of fsys that hold the stack: the root and each top-level
// directory with a detect file and none of the unless files, so a repository with its Go code
// in api/ and its TypeScript in web/ gets both checked (a tenant's layout, 2026-12-02).
// Hidden, dependency and test-input directories are skipped; a stack deeper down is not found.
func stackDirs(fsys fs.FS, detect, unless []string) []string {
	if len(detect) == 0 {
		return nil
	}
	candidates := []string{"."}
	entries, _ := fs.ReadDir(fsys, ".") // an unreadable root leaves only the root itself
	for _, e := range entries {
		if n := e.Name(); e.IsDir() && !strings.HasPrefix(n, ".") && !slices.Contains(ignoredDirs, n) {
			candidates = append(candidates, n)
		}
	}
	var dirs []string
	for _, d := range candidates {
		has := func(f string) bool { _, err := fs.Stat(fsys, path.Join(d, f)); return err == nil }
		if slices.ContainsFunc(detect, has) && !slices.ContainsFunc(unless, has) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

var unsafeDirName = regexp.MustCompile(`[^a-z0-9_-]+`)

// inDir is the tool run in dir: the root keeps the tool's name, a subdirectory adds its own,
// so logs, reports and finding rule ids say which part of the repository they are about.
func inDir(t check.Tool, dir string) check.Tool {
	if dir == "." {
		return t
	}
	slug := strings.Trim(unsafeDirName.ReplaceAllString(strings.ToLower(dir), "-"), "-")
	if slug == "" {
		slug = "dir"
	}
	t.Dir, t.Name = dir, t.Name+"-"+slug
	return t
}

// present keeps each tool once for every directory that holds its stack at the base or in the
// changed checkout, so a stack the project lists before it has any code (a new repository, a
// docs-only change) runs no tool that can only fail; those stacks are named in absent. A pack
// with no detect files runs once at the root. Stacks of which no tool runs, because the worker
// lacks them all, are named in unchecked when the patch changes a file of theirs other than a
// Markdown document: only then did nothing look at changed code.
func present(workspace string, tools []stackTool, changed []string) (keep []check.Tool, absent, unchecked []string) {
	var fsys fs.FS
	if root, err := os.OpenRoot(workspace); err == nil {
		defer func() { _ = root.Close() }()
		fsys = root.FS()
	}
	type state struct{ found, ran, touched bool }
	stacks := map[string]*state{}
	names := map[string]bool{}
	for _, t := range tools {
		st := stacks[t.stack]
		if st == nil {
			st = &state{}
			stacks[t.stack] = st
		}
		dirs := toolDirs(fsys, t)
		if len(dirs) == 0 {
			continue
		}
		st.found = true
		st.touched = st.touched || slices.ContainsFunc(dirs, func(d string) bool { return touches(d, changed) })
		if t.missing {
			continue
		}
		st.ran = true
		for _, d := range dirs {
			keep = append(keep, uniqueName(inDir(t.Tool, d), names))
		}
	}
	for _, s := range slices.Sorted(maps.Keys(stacks)) {
		switch st := stacks[s]; {
		case !st.found:
			absent = append(absent, s)
		case !st.ran && st.touched:
			unchecked = append(unchecked, s)
		}
	}
	return keep, absent, unchecked
}

// toolDirs are the directories a tool runs in: the root for a pack without detect files, else
// those that hold its stack at the base or in the changed checkout (the root when the checkout
// cannot be read).
func toolDirs(fsys fs.FS, t stackTool) []string {
	if len(t.detect) == 0 {
		return []string{"."}
	}
	dirs := slices.Clone(t.baseDirs)
	if fsys != nil {
		dirs = append(dirs, stackDirs(fsys, t.detect, t.unless)...)
	} else {
		dirs = append(dirs, ".")
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

// uniqueName numbers a tool whose name another one has (web.app and web-app make one slug), so
// neither overwrites the other's log and report.
func uniqueName(t check.Tool, names map[string]bool) check.Tool {
	name := t.Name
	for n := 2; names[t.Name]; n++ {
		t.Name = name + "-" + strconv.Itoa(n)
	}
	names[t.Name] = true
	return t
}

// touches reports whether a changed path other than a Markdown document is in dir.
func touches(dir string, changed []string) bool {
	return slices.ContainsFunc(changed, func(p string) bool {
		return !strings.HasSuffix(p, ".md") && (dir == "." || strings.HasPrefix(p, dir+"/"))
	})
}

// changedPaths are the files a patch touches, from its `---` and `+++` lines.
func changedPaths(patch []byte) []string {
	var out []string
	for line := range strings.Lines(string(patch)) {
		rest, ok := strings.CutPrefix(line, "+++ ")
		if !ok {
			rest, ok = strings.CutPrefix(line, "--- ")
		}
		if !ok {
			continue
		}
		rest = strings.Trim(strings.TrimRight(rest, "\t\r\n"), `"`)
		if p, ok := strings.CutPrefix(rest, "b/"); ok {
			out = append(out, p)
		} else if p, ok := strings.CutPrefix(rest, "a/"); ok {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// runChecks runs the verify command in the changed checkout as the agent user and returns
// the findings that block, as the jobs API expects them. Reports stay in the job's artifacts.
func (r *Runner) runChecks(ctx context.Context, claim jobsapi.ClaimResponse, workspace, base, verify string, stackTools []stackTool, patch []byte) ([]json.RawMessage, string, error) {
	tools, absent, unchecked := present(workspace, stackTools, changedPaths(patch))
	if len(unchecked) > 0 {
		// The patch changed a stack's code but the worker has none of its tools, so nothing
		// compiled or linted it: the gate must not take the patch for a checked one. The review
		// gate reads this event, so a job that cannot record it fails instead of passing.
		r.log().WarnContext(ctx, "stack not checked: the worker lacks every tool of a stack the patch changed", "job", claim.JobID, "stacks", unchecked)
		if err := r.mustEvent(ctx, claim, "check.stack_unchecked"); err != nil {
			return nil, "", err
		}
	}
	if len(absent) > 0 {
		// Not a gap of the patch: the stack's files are not there yet, so its tools have nothing to check.
		r.log().InfoContext(ctx, "stack tools not run: none of the stack's detect files is in the checkout", "job", claim.JobID, "stacks", absent)
		r.event(ctx, claim, "check.stack_absent")
	}
	if verify == "" && len(tools) == 0 {
		// A patch that no check looked at must not pass for a checked one: say so in the job's
		// events and the logs, where the Verifier and the owner can see it.
		r.log().WarnContext(ctx, "nothing to check: the project has no verify command and no stack tool ran", "job", claim.JobID)
		if err := r.mustEvent(ctx, claim, "check.nothing_to_run"); err != nil {
			return nil, "", err
		}
	}
	if !safeSegment(claim.JobID) {
		return nil, "", errors.New("runner: unsafe job id")
	}
	out := filepath.Join(r.ArtifactDir, claim.JobID, attemptOf(claim), "check")
	if err := r.reportDir(out); err != nil {
		return nil, "", err
	}
	if err := r.mustEvent(ctx, claim, "check.started"); err != nil { // the review gate finds this check's events by it
		return nil, "", err
	}
	opts := check.Options{Dir: workspace, Out: out, Verify: verify, Tools: tools, Docs: check.DefaultDocKinds(), Base: base, Timeout: checkTimeout}
	if r.AgentUID != 0 {
		home := r.homeFor(claim.Job.Tenant)
		opts.Agent = &check.Agent{UID: uint32(r.AgentUID), GID: uint32(r.AgentGID), Home: home, Env: r.toolEnv(home, r.TmpFor(workspace))} //nolint:gosec // ids come from the worker's own configuration
	}
	rep, err := check.Run(ctx, opts)
	if err != nil {
		return nil, "", fmt.Errorf("runner: check: %w", err)
	}
	r.event(ctx, claim, "check.finished")
	var found []json.RawMessage
	for _, f := range rep.New {
		b, err := json.Marshal(f)
		if err != nil {
			return nil, "", fmt.Errorf("runner: %w", err)
		}
		found = append(found, b)
	}
	suite := checkSuite(verify, tools, rep.SARIFSteps)
	if !rep.Complete || !r.patchStillMatches(ctx, workspace, base, patch) {
		suite = "partial:" + suite
	}
	return found, suite, nil
}

// patchStillMatches prevents checks that rewrite the checkout from confirming a different patch.
func (r *Runner) patchStillMatches(ctx context.Context, workspace, base string, patch []byte) bool {
	after, err := r.Git.Diff(ctx, workspace, base)
	if err != nil {
		r.log().WarnContext(ctx, "could not compare patch after checks", "error", err)
	}
	return err == nil && bytes.Equal(after, patch)
}

// reportDir creates the directory for check reports. The tools write there as the agent user
// and the runner writes the logs, so it is shared and sticky: neither can replace the other's
// files, and the kernel does not follow another user's symlink in it.
func (r *Runner) reportDir(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o751); err != nil { //nolint:gosec // see writeArtifact
		return fmt.Errorf("runner: %w", err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("runner: %w", err)
	}
	if r.AgentUID == 0 {
		return nil
	}
	if err := os.Chmod(dir, 0o777|os.ModeSticky); err != nil {
		return fmt.Errorf("runner: %w", err)
	}
	return nil
}

// toolEnv is the part of the worker environment project commands need: the egress proxy,
// without which a package download cannot work, and the job's own TMPDIR. Credentials never go
// to them, and neither does the preview proxy: a project's own tests may use plain http to the
// worker itself.
func (r *Runner) toolEnv(home, tmp string) []string {
	var env []string
	if tmp != "" {
		env = append(env, "TMPDIR="+tmp)
	}
	if dir := r.shimsDir(home); dir != "" {
		env = append(env, "PATH="+dir+":"+os.Getenv("PATH")) //nolint:forbidigo // the checks need the worker's PATH, with the shims first
	}
	for _, k := range []string{"HTTPS_PROXY", "NO_PROXY", "GOPROXY"} {
		if v := r.Env[k]; v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}
