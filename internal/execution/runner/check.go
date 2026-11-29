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
	"os"
	"path/filepath"
	"slices"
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
		found, missing := packs.ToolsWith([]string{s}, func(name string) bool { return r.hasExecutable(home, name) })
		skipped = append(skipped, missing...)
		for _, t := range found {
			atBase := slices.ContainsFunc(packs[s].Detect, func(f string) bool { _, err := root.Stat(f); return err == nil })
			tools = append(tools, stackTool{Name: t.Name, Command: t.Command, Category: t.Category, stack: s, detect: packs[s].Detect, atBase: atBase})
		}
	}
	return p.Verify, tools, skipped
}

// stackTool is a stack pack's check with the files that say the stack is in the checkout.
type stackTool struct {
	check.Tool
	stack  string
	detect []string
	// atBase is true when a detect file was in the checkout before the agent ran: a patch that
	// deletes it does not switch the stack's checks off.
	atBase bool
}

// present keeps the tools whose stack has a detect file at the base or in the changed checkout, so a stack the
// project lists before it has any code (a new repository, a docs-only change) runs no tool
// that can only fail; the rest are named in absent. A pack with no detect files always runs.
func present(workspace string, tools []stackTool) (keep []check.Tool, absent []string) {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		for _, t := range tools {
			keep = append(keep, t.Tool)
		}
		return keep, nil
	}
	defer func() { _ = root.Close() }()
	has := func(f string) bool { _, err := root.Stat(f); return err == nil }
	for _, t := range tools {
		if len(t.detect) == 0 || t.atBase || slices.ContainsFunc(t.detect, has) {
			keep = append(keep, t.Tool)
		} else if !slices.Contains(absent, t.stack) {
			absent = append(absent, t.stack)
		}
	}
	return keep, absent
}

// runChecks runs the verify command in the changed checkout as the agent user and returns
// the findings that block, as the jobs API expects them. Reports stay in the job's artifacts.
func (r *Runner) runChecks(ctx context.Context, claim jobsapi.ClaimResponse, workspace, base, verify string, stackTools []stackTool, patch []byte) ([]json.RawMessage, string, error) {
	tools, absent := present(workspace, stackTools)
	if len(absent) > 0 {
		// Not a gap of the patch: the stack's files are not there yet, so its tools have nothing to check.
		r.log().InfoContext(ctx, "stack tools not run: none of the stack's detect files is in the checkout", "job", claim.JobID, "stacks", absent)
		r.event(ctx, claim, "check.stack_absent")
	}
	if verify == "" && len(tools) == 0 {
		// A patch that no check looked at must not pass for a checked one: say so in the job's
		// events and the logs, where the Verifier and the owner can see it.
		r.log().WarnContext(ctx, "nothing to check: the project has no verify command and no stack tool ran", "job", claim.JobID)
		r.event(ctx, claim, "check.nothing_to_run")
	}
	if !safeSegment(claim.JobID) {
		return nil, "", errors.New("runner: unsafe job id")
	}
	out := filepath.Join(r.ArtifactDir, claim.JobID, attemptOf(claim), "check")
	if err := r.reportDir(out); err != nil {
		return nil, "", err
	}
	r.event(ctx, claim, "check.started")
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
