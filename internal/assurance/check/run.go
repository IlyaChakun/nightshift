package check

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ilyachakun/nightshift/internal/assurance/rubric"
)

// Tool is one check. Its command runs in the worktree through sh and writes a SARIF log
// to the path in $NIGHTSHIFT_SARIF. A tool that finds nothing may write nothing.
type Tool struct {
	Name     string
	Command  string
	Category string // finding category, see schemas/finding.json
}

// Options of one run.
type Options struct {
	Dir      string    // the worktree
	Out      string    // where logs and SARIF go (the job's artifacts directory)
	Verify   string    // the project's own verify command; empty skips it
	Tools    []Tool    // factory tools
	Baseline []Finding // findings of main; only others block
	Timeout  time.Duration
	// Docs are the document kinds to lint (doc-lint); nil lints none.
	Docs []DocKind
	// Base is the commit the patch starts from; with it, a dependency added without a research
	// record is a finding. Empty skips the rule.
	Base string
	// Judge and Cards turn on the L4 rubrics: Cards returns the cards of a document kind, Judge
	// answers them. Either nil skips the rubrics. A judge that fails (a limit, a bad reply)
	// gives a warning finding, never a block, so a model outage cannot stop every task.
	Judge rubric.Judge
	Cards func(kind string) ([]rubric.Card, error)
	// Agent runs the commands as this user and group, with Home as HOME, so repository code
	// never runs with the runner's rights. Nil runs them as the caller.
	Agent *Agent
}

// Agent is the unprivileged user that runs a project's commands.
type Agent struct {
	UID, GID uint32
	Home     string
	Env      []string // extra variables, for example the egress proxy
}

// Report is the result of a run. New holds what blocks or warns the author: findings the
// baseline lacks, plus every failure of a command that produced no report.
type Report struct {
	All        []Finding
	New        []Finding
	Complete   bool  // every configured command exited successfully and its report could be read
	SARIFSteps []int // positions of the steps that emitted a report
}

var safeName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// maxTail is how much of a failing command's output goes into a finding.
const maxTail = 1500

// Run runs the verify command and every tool. A command that cannot start is an error;
// a command that fails is a finding, so the author sees it and can fix it.
func Run(ctx context.Context, o Options) (Report, error) {
	if err := os.MkdirAll(o.Out, 0o750); err != nil {
		return Report{}, fmt.Errorf("check: %w", err)
	}
	var all, failures []Finding
	report := Report{Complete: true}
	steps := o.Tools
	if o.Verify != "" {
		steps = append([]Tool{{Name: "verify", Command: o.Verify, Category: "code"}}, steps...)
	}
	for i, t := range steps {
		if !safeName.MatchString(t.Name) {
			return Report{}, fmt.Errorf("check: tool name %q must match %s", t.Name, safeName)
		}
		result, err := runTool(ctx, o, t)
		if err != nil {
			return Report{}, err
		}
		all = append(all, result.findings...)
		failures = append(failures, result.failures...)
		report.Complete = report.Complete && result.complete
		if result.sarif {
			report.SARIFSteps = append(report.SARIFSteps, i)
		}
	}
	docs, err := DocFindings(o.Dir, o.Docs)
	if err != nil {
		return Report{}, err
	}
	all = append(all, docs...)
	deps, err := DependencyFindings(ctx, o.Dir, o.Base, o.Agent)
	if err != nil {
		return Report{}, err
	}
	all = append(all, deps...)
	if o.Judge != nil && o.Cards != nil {
		rf, err := RubricFindings(ctx, o.Dir, o.Docs, o.Cards, o.Judge)
		all = append(all, rf...)
		if err != nil {
			all = append(all, judgeUnavailable(err))
		}
	}
	report.New = append(NewViolations(o.Baseline, all), failures...)
	all = append(all, failures...)
	report.All = all
	return report, nil
}

// judgeUnavailable reports that the L4 rubrics did not run, so the gap is visible.
func judgeUnavailable(err error) Finding {
	f := Finding{
		RuleID: "rubric.judge-unavailable", Category: "process", Severity: Warn, LayerCaught: "L4",
		Message: "the L4 rubrics did not all run",
	}
	f.Fingerprint = fingerprint(f, nil) // fixed text: which card failed must not make the warning look new
	f.Message += ": " + firstLineOf(err.Error())
	return f
}

func firstLineOf(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

type toolResult struct {
	findings, failures []Finding
	sarif, complete    bool
}

func runTool(ctx context.Context, o Options, t Tool) (toolResult, error) {
	if o.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.Timeout)
		defer cancel()
	}
	sarif := filepath.Join(o.Out, t.Name+".sarif")
	if err := os.Remove(sarif); err != nil && !errors.Is(err, os.ErrNotExist) {
		return toolResult{}, fmt.Errorf("check: %w", err)
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "sh", "-c", t.Command) //nolint:gosec // G204: the command comes from the runner, not from the agent
	cmd.Dir, cmd.Stdout, cmd.Stderr = o.Dir, &out, &out
	cmd.WaitDelay = time.Second                                                                               // a child that keeps the pipe open must not outlive the timeout
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "NIGHTSHIFT_SARIF=" + sarif} //nolint:forbidigo // the tool needs the runner's PATH and HOME, nothing else
	if o.Agent != nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: o.Agent.UID, Gid: o.Agent.GID}}
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + o.Agent.Home, "NIGHTSHIFT_SARIF=" + sarif} //nolint:forbidigo // the tool needs the runner's PATH, nothing else
		cmd.Env = append(cmd.Env, o.Agent.Env...)
	}
	runErr := cmd.Run()
	if werr := os.WriteFile(filepath.Join(o.Out, t.Name+".log"), out.Bytes(), 0o600); werr != nil {
		return toolResult{}, fmt.Errorf("check: %w", werr)
	}
	f, perr := os.Open(sarif) //nolint:gosec // G304: the path is built from a validated tool name
	if perr == nil {
		defer func() { _ = f.Close() }()
		found, err := ParseSARIF(f, t.Category, "L1")
		if err != nil {
			return toolResult{failures: []Finding{failure(t, "wrote an invalid report: "+err.Error(), out.Bytes())}, sarif: true}, nil
		}
		return toolResult{findings: found, sarif: true, complete: runErr == nil}, nil
	}
	reportPresent := !errors.Is(perr, os.ErrNotExist)
	if runErr != nil {
		return toolResult{failures: []Finding{failure(t, "failed: "+runErr.Error(), out.Bytes())}, sarif: reportPresent}, nil
	}
	return toolResult{sarif: reportPresent, complete: !reportPresent}, nil
}

// EnvironmentSuffix ends the rule id of a failure the environment caused (the network, the
// package registry, a killed process), not the patch: it still blocks, but a new Builder round
// cannot fix it.
const EnvironmentSuffix = ".environment"

// environmentMarkers are lines that mean a command could not run, whatever the code: the
// package registry, name resolution, the proxy, the disk.
var environmentMarkers = []string{
	"npm ERR! canceled", "npm error canceled", "npm ERR! network", "npm error network",
	"Could not resolve host", "Temporary failure in name resolution", "TLS handshake timeout",
	"proxyconnect tcp", "No space left on device",
}

// networkErrnos mean the same in a tool's own output, but a test suite prints them when the
// patch broke a server or tests offline handling, so they do not count for `verify`.
var networkErrnos = []string{"ECONNRESET", "ETIMEDOUT", "EAI_AGAIN", "ENOTFOUND"}

// environmentLines is how many last lines of the output are read for a marker: the cause of a
// command that could not run is at its end, a test's own log is above it.
const environmentLines = 20

// environmentFailure reports whether a failed command's error or the end of its output names a
// cause outside the patch.
func environmentFailure(tool, what string, output []byte) bool {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) > environmentLines {
		lines = lines[len(lines)-environmentLines:]
	}
	text := what + "\n" + strings.Join(lines, "\n")
	markers := environmentMarkers
	if tool != "verify" {
		markers = append(slices.Clone(markers), networkErrnos...)
	}
	return slices.ContainsFunc(markers, func(m string) bool { return strings.Contains(text, m) })
}

func failure(t Tool, what string, output []byte) Finding {
	tail := strings.TrimSpace(string(output))
	if len(tail) > maxTail {
		tail = "..." + tail[len(tail)-maxTail:]
	}
	f := Finding{
		RuleID: t.Name + ".failed", Category: t.Category, Severity: Block, LayerCaught: "L1",
		Message: t.Name + " " + what,
	}
	if environmentFailure(t.Name, what, output) {
		f.RuleID, f.Category = t.Name+EnvironmentSuffix, "process"
		f.Message = t.Name + " could not run (the environment, not the patch): " + what
	}
	if tail != "" {
		f.Message += "\n" + tail
	}
	f.Message = truncate(strings.ToValidUTF8(f.Message, ""), maxMessage)
	f.Fingerprint = fingerprint(f, nil)
	return f
}
