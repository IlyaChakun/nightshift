package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/customization/stack"
	"github.com/ilyachakun/nightshift/internal/execution/gitops"
	"github.com/ilyachakun/nightshift/internal/execution/harness"
	"github.com/ilyachakun/nightshift/internal/execution/harness/claude"
	"github.com/ilyachakun/nightshift/internal/execution/harness/codex"
	"github.com/ilyachakun/nightshift/internal/execution/harness/fake"
	"github.com/ilyachakun/nightshift/internal/execution/harness/supervise"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
	"github.com/ilyachakun/nightshift/internal/execution/runner"
	"github.com/ilyachakun/nightshift/internal/execution/toolchain"
	"github.com/ilyachakun/nightshift/schemas"
)

// nightshiftGID is the group of the nightshift user in its image, which owns the mirrors.
const nightshiftGID = 10001

func work(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("work", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("jobs-url", "http://nightshift:8081", "base URL of the jobs API")
	secrets := fs.String("secrets", config.DefaultSecretsDir, "directory with compose secrets")
	id := fs.String("worker-id", "worker-1", "name of this worker in the book")
	repos := fs.String("repos", "/repos", "repository mirrors (read-only)")
	workDir := fs.String("work", "/work", "task checkouts")
	artifacts := fs.String("artifacts", "/artifacts", "job artifacts")
	rolesDir := fs.String("roles", "/roles", "role instructions (roles/<name>.md)")
	skillsDir := fs.String("skills", "/skills", "skills: own/ and vendor/")
	stacksDir := fs.String("stacks", "/stacks", "stack packs (stacks/<name>/pack.yaml); missing means no stack tools")
	agentUID := fs.Int("agent-uid", 0, "run the agent and project commands as this uid; 0 keeps the current user")
	agentGID := fs.Int("agent-gid", 0, "group of the agent user")
	mirrorGID := fs.Int("mirror-gid", nightshiftGID, "group that owns the mirrors; only the clone gets it")
	toolchainURL := fs.String("toolchain-url", "", "install service for project toolchains (ADR 0010); empty runs mise in this container")
	stall := fs.Duration("stall-after", 30*time.Minute, "stop an agent run with no output for this long; 0 switches it off (a role or tenant may override)")
	repeat := fs.Int("repeat-limit", 6, "stop an agent run that makes the same tool call this many times in a row; 0 switches it off")
	heartbeat := fs.Duration("heartbeat", 0, "how often a running job extends its lease; 0 means 30 s (the CI stack uses a shorter one with a short lease)")
	subLease := fs.String("sub-lease", "", "directory shared by every stack on the machine; a subscription job holds a lock there while its agent runs (ADR 0036); empty takes none")
	scenario := fs.String("fake-scenario", "", "scenario file for the fake harness (tests and demos)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	token, err := (config.Secrets{Dir: *secrets}).Read(secretWorkerToken)
	if err != nil {
		log.Error("work failed", "error", err)
		return exitFailure
	}
	env, err := readEnvDir(*secrets, "harness")
	if err != nil {
		log.Error("work failed", "error", err)
		return exitFailure
	}
	passEnv(env)
	packs, err := loadStacks(*stacksDir)
	if err != nil {
		log.Error("work failed", "error", err)
		return exitFailure
	}
	r := &runner.Runner{
		Stacks: packs,
		Env:    env, AgentUID: *agentUID, AgentGID: *agentGID, AgentHome: agentHome(*agentUID),
		Jobs:     &jobsapi.Client{BaseURL: *url, WorkerToken: token},
		WorkerID: *id, Heartbeat: *heartbeat,
		Git:       &gitops.Git{Dir: *repos, UID: uint32(*agentUID), GID: uint32(*agentGID), MirrorGID: uint32(*mirrorGID)}, //nolint:gosec // a uid and gid fit in 32 bits
		SharedTmp: "/tmp",                                                                                                  // the worker's tmpfs (deploy/docker-compose.yml); the agent's files there go after each job
		WorkDir:   *workDir, ArtifactDir: *artifacts, RolesDir: *rolesDir, SkillsDir: *skillsDir, StandardsDir: jobsapi.StandardsDir,
		Harness: harnessFor(*scenario, uint32(*agentUID), uint32(*agentGID)), //nolint:gosec // a uid and gid fit in 32 bits,
		Schema:  func(path string) ([]byte, error) { return schemas.FS().ReadFile(trimSchemaDir(path)) },
		Wait:    20 * time.Second, Log: log, SubLease: *subLease,
		// The worker's defaults; a role's limits and a tenant's budget.run go over them (ADR 0019).
		Supervise: supervise.Policy{StallAfter: *stall, RepeatLimit: *repeat},
	}
	r.Drain = drainOnSignal(ctx, log)
	if *toolchainURL != "" {
		r.Installer = toolchain.Client{URL: *toolchainURL, Token: strings.TrimSpace(token)}
	}
	shutdownTracing, err := tracing(ctx, "nightshift-worker")
	if err != nil {
		log.Error("work failed", "error", err)
		return exitFailure
	}
	defer func() { _ = shutdownTracing(context.WithoutCancel(ctx)) }()
	if err := r.Loop(ctx); err != nil {
		log.Error("work failed", "error", err)
		return exitFailure
	}
	return exitOK
}

// drainOnSignal closes the returned channel on SIGUSR1: the worker finishes its job and claims no
// more (runner.Runner.Drain). The goroutine ends with ctx.
func drainOnSignal(ctx context.Context, log *slog.Logger) <-chan struct{} {
	usr1 := make(chan os.Signal, 1)
	signal.Notify(usr1, syscall.SIGUSR1)
	drain := make(chan struct{})
	go func() {
		defer signal.Stop(usr1)
		select {
		case <-usr1:
			log.InfoContext(ctx, "worker draining: the running job finishes, no new job is claimed")
			close(drain)
		case <-ctx.Done():
		}
	}()
	return drain
}

// harnessFor maps a job's harness to an adapter. Roles keep the same explicit tool list
// until role files carry their own (phase 3).
func harnessFor(scenario string, uid, gid uint32) func(jobsapi.Job) (harness.Harness, error) {
	// One fake harness for the whole run: it replays its steps in order across jobs.
	var (
		fakeOnce sync.Once
		fakeH    harness.Harness
		fakeErr  error
	)
	return func(job jobsapi.Job) (harness.Harness, error) {
		home := runner.HomeFor(agentHome(int(uid)), job.Tenant) // the tenant's own HOME, for every harness's state
		if job.Harness == "claude" {
			return claudeFor(job, home, uid, gid)
		}
		if job.Harness == "codex" {
			auth := codex.Auth(job.Auth)
			if auth != codex.APIKey && auth != codex.ChatGPT {
				return nil, fmt.Errorf("work: codex supports auth api_key and chatgpt, provider %q has %q", job.Provider, job.Auth)
			}
			if auth == codex.ChatGPT && job.BaseURL != "" {
				return nil, fmt.Errorf("work: provider %q: a chatgpt login reaches only OpenAI, not %s", job.Provider, job.BaseURL)
			}
			// The container is the boundary (ADR 0004); the CLI's own sandbox needs namespaces it lacks.
			return &codex.Harness{
				Auth: auth, Model: job.Model, Effort: job.Effort, BaseURL: job.BaseURL, KeyEnv: job.KeyEnv, Sandbox: "danger-full-access",
				Home: home, AgentUID: uid, AgentGID: gid,
			}, nil
		}
		if job.Harness != "fake" || scenario == "" {
			return nil, fmt.Errorf("work: no harness %q for provider %q", job.Harness, job.Provider)
		}
		fakeOnce.Do(func() {
			h, err := fake.Load(scenario)
			if err != nil {
				fakeErr = errors.New("work: " + err.Error())
				return
			}
			h.AgentUID, h.AgentGID = uid, gid
			fakeH = h
		})
		return fakeH, fakeErr
	}
}

// claudeFor is the claude adapter of a job; an auth it does not know is refused, never run
// without --bare.
func claudeFor(job jobsapi.Job, home string, uid, gid uint32) (harness.Harness, error) {
	if !claude.Auth(job.Auth).Known() {
		return nil, fmt.Errorf("work: claude supports auth subscription, api_key and org_api_key, provider %q has %q", job.Provider, job.Auth)
	}
	return &claude.Harness{
		Auth: claude.Auth(job.Auth), Model: job.Model, Effort: job.Effort, Home: home, AgentUID: uid, AgentGID: gid,
		PermissionMode: "acceptEdits", AllowedTools: []string{"Read", "Edit", "Write", "Glob", "Grep", "Bash"},
		BrowserMCP: browserMCP,
	}, nil
}

// browserMCP is the browser tool of acceptance jobs, pinned in the worker image (Dockerfile,
// PLAYWRIGHT_MCP_VERSION).
const browserMCP = "/opt/playwright-mcp/bin/playwright-mcp"

// agentEnv are the non-secret settings of the worker container that the agent CLIs read: the
// egress proxies, without which they have no network (HTTP_PROXY and its lower-case twins reach
// only the previews), and telemetry (compose).
var agentEnv = []string{
	"HTTPS_PROXY", "NO_PROXY", "HTTP_PROXY", "http_proxy", "no_proxy", "GOPROXY", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "CLAUDE_CODE_ENABLE_TELEMETRY",
	"CLAUDE_CODE_ENHANCED_TELEMETRY_BETA", "OTEL_TRACES_EXPORTER",
	"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_METRICS_EXPORTER", "OTEL_LOGS_EXPORTER",
}

// passEnv copies the settings in agentEnv that are set into env.
func passEnv(env map[string]string) {
	for _, k := range agentEnv {
		if v := os.Getenv(k); v != "" { //nolint:forbidigo // a fixed list of settings, not secrets
			env[k] = v
		}
	}
}

// readEnvDir reads <secrets>/<name>/: one file per credential, the file name is the variable.
// A missing directory means no credentials.
func readEnvDir(secrets, name string) (map[string]string, error) {
	dir := filepath.Join(secrets, name)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("work: %w", err)
	}
	env := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name())) //nolint:gosec // the secrets directory is configuration
		if err != nil {
			return nil, fmt.Errorf("work: %w", err)
		}
		env[e.Name()] = strings.TrimSpace(string(raw))
	}
	return env, nil
}

func trimSchemaDir(path string) string {
	const prefix = "schemas/"
	if len(path) > len(prefix) && path[:len(prefix)] == prefix {
		return path[len(prefix):]
	}
	return path
}

// agentHome is the HOME of the agent user, where the project's verify command runs. Without
// a separate agent user the worker runs no repository commands.
func agentHome(uid int) string {
	if uid == 0 {
		return ""
	}
	return "/home/agent"
}

// loadStacks reads the stack packs; a missing directory means none, so a worker started
// without them runs only the project's verify command.
func loadStacks(dir string) (stack.Packs, error) {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return stack.Packs{}, nil
	}
	return stack.Load(os.DirFS(dir))
}
