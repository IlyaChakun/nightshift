package composelocal

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

// Labels the adapter puts on every container, so Status needs no state of its own: a restart
// reads them back from the engine.
const (
	labelRevision = "ns.revision"
	labelPrevious = "ns.previous"
)

// Limits of a service that sets none and whose tenant sets none either.
const (
	defaultCPUs   = 1.0
	defaultMemory = "1g"
	defaultPids   = 256
)

// reason is the tail of what a failed command printed, ready to append to an error.
func reason(out []byte) string {
	msg := strings.TrimSpace(string(out))
	if r := []rune(msg); len(r) > 600 {
		msg = "…" + string(r[len(r)-600:])
	}
	if msg == "" {
		return ""
	}
	return ": " + msg
}

// Config is the `compose-local` entry of project.yaml, plus the project's own smoke command.
type Config struct {
	Tenant string  // the tenant this deployer serves; Release and Rollback carry no environment
	Entry  string  // the compose service that serves the preview
	CPUs   float64 // per service; 0 means the default
	Memory string  // per service, for example "2g"; empty means the default
	// Smoke is the project's own check, run after the healthchecks; empty means none.
	Smoke string
	// PreviewNetwork is the instance's network that its preview egress proxy shares with
	// previews. When set, a preview's entry service joins it under the name
	// `<project>.preview.internal`, and that name is the URL the worker opens. Empty keeps the
	// loopback URL only.
	PreviewNetwork string
	// Prefix starts every compose project name, so two instances on one engine never share an
	// environment; empty means "ns".
	Prefix string
}

// previewKey is the network key the adapter adds to a preview's recipe; previewSuffix is the
// name suffix the preview egress proxy allows. `.internal` is reserved for private use, so no
// public name ends in it.
const (
	previewKey    = "ns-preview"
	previewSuffix = ".preview.internal"
)

// Tree is a checkout the adapter works in: the code at the revision under test, and the recipe
// as it is on main (the code under test cannot change the rules it runs under).
type Tree struct {
	Dir    string // the code at the revision; the only place a bind mount may point into
	Recipe string // absolute path of the compose file, read from main
	// Main is a clean checkout of main. The project's smoke check runs there, not in Dir: a check
	// from the code under test would run on the host with the deployer's rights.
	Main string
}

// Checkouts gives the adapter a tree at a revision for an environment. A running stack may bind
// mount files of its tree, so the tree must outlive the call: the provider keeps it until the
// environment is taken down or replaced, and the returned func only says the adapter is done.
type Checkouts interface {
	Checkout(ctx context.Context, e deployapi.EnvRef, rev deployapi.Revision) (Tree, func(), error)
	// Render stores the rewritten recipe of a project and returns its path. The provider owns the
	// directory, so the adapter never builds a path from a name that came with a request.
	Render(proj string, data []byte) (string, error)
}

// Exec runs a program and returns its standard output. The real one runs the docker CLI; tests
// replace it.
type Exec interface {
	Run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error)
}

// Deployer is the compose-local adapter.
type Deployer struct {
	Cfg       Config
	Checkouts Checkouts
	Exec      Exec
	// Work is a directory for the rendered recipes, outside every checkout.
	Work string

	mu sync.Mutex // one Up, Release or Rollback at a time: they share the rendered files
}

var _ deployapi.Deployer = (*Deployer)(nil)

var serviceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

var safeName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ValidPrefix says whether p may start compose project names (Config.Prefix): lower-case
// letters, digits and dashes, short enough to leave room for a tenant and a task in a DNS label.
func ValidPrefix(p string) bool { return len(p) <= 16 && safeName.MatchString(p) }

// project is the compose project of an environment: `<prefix>-<tenant>-<task>` for a preview,
// `<prefix>-<tenant>-env-<name>` for a named environment, or `<prefix>-<tenant>-prod` for the
// project's single release target, with the prefix "ns" unless Config.Prefix says otherwise.
func (d *Deployer) project(e deployapi.EnvRef) (string, error) {
	prefix := cmp.Or(d.Cfg.Prefix, "ns")
	if !ValidPrefix(prefix) {
		return "", fmt.Errorf("composelocal: %q is not a safe project prefix", prefix)
	}
	name, err := EnvName(e)
	if err != nil || !safeName.MatchString(e.Tenant) {
		return "", fmt.Errorf("composelocal: %q/%q/%q is not a safe environment name", e.Tenant, e.Task, e.Env)
	}
	return prefix + "-" + e.Tenant + "-" + name, nil
}

// EnvName is the part of a project or directory name that tells an environment apart: the task,
// `env-<name>`, or `prod` for the single release target. A preview of a named environment, a
// task named like an environment (`prod`, `env-...`), and a name that is not a lower-case slug
// are refused, so a preview can never name the project of an environment.
func EnvName(e deployapi.EnvRef) (string, error) {
	switch {
	case e.Task != "" && e.Env != "":
		return "", errors.New("composelocal: a preview belongs to no named environment")
	case e.Task == "prod" || strings.HasPrefix(e.Task, "env-"):
		return "", fmt.Errorf("composelocal: task %q is named like an environment", e.Task)
	case e.Task != "" && safeName.MatchString(e.Task):
		return e.Task, nil
	case e.Task != "":
		return "", fmt.Errorf("composelocal: %q is not a safe task name", e.Task)
	case e.Env == "":
		return "prod", nil
	case safeName.MatchString(e.Env):
		return "env-" + e.Env, nil
	}
	return "", fmt.Errorf("composelocal: %q is not a safe environment name", e.Env)
}

func (d *Deployer) compose(ctx context.Context, dir, proj string, args ...string) ([]byte, error) {
	out, err := d.Exec.Run(ctx, dir, nil, "docker", append([]string{"compose", "-p", proj}, args...)...)
	if err != nil {
		// The engine says why on standard error; without it a refused build or a missing image is a bare exit status.
		return out, fmt.Errorf("docker compose %s: %w%s", strings.Join(args[:min(len(args), 2)], " "), err, reason(out))
	}
	return out, nil
}

// Up checks the recipe file, renders it, refuses it when Lint finds a forbidden setting, rewrites it with
// loopback ports, limits and labels, and brings the stack up and waits for its healthchecks.
func (d *Deployer) Up(ctx context.Context, e deployapi.EnvRef, rev deployapi.Revision) (deployapi.Endpoint, error) {
	return d.up(ctx, e, rev, "")
}

func (d *Deployer) up(ctx context.Context, e deployapi.EnvRef, rev, previous deployapi.Revision) (deployapi.Endpoint, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	proj, err := d.project(e)
	if err != nil {
		return deployapi.Endpoint{}, err
	}
	tree, done, err := d.Checkouts.Checkout(ctx, e, rev)
	if err != nil {
		return deployapi.Endpoint{}, fmt.Errorf("composelocal: checkout %s: %w", rev, err)
	}
	defer done()
	// The render reads files by itself, so what it may read is checked first.
	if bad, err := lintFiles(tree); err != nil {
		return deployapi.Endpoint{}, err
	} else if len(bad) > 0 {
		return deployapi.Endpoint{}, &RecipeError{Violations: bad}
	}
	rendered, err := d.compose(ctx, tree.Dir, proj, "--project-directory", tree.Dir, "-f", tree.Recipe, "config", "--no-env-resolution", "--format", "json")
	if err != nil {
		return deployapi.Endpoint{}, fmt.Errorf("composelocal: render: %w", err)
	}
	bad, err := Lint(rendered, tree.Dir, proj)
	if err != nil {
		return deployapi.Endpoint{}, err
	}
	if len(bad) > 0 {
		return deployapi.Endpoint{}, &RecipeError{Violations: bad}
	}
	safe, err := d.rewrite(rendered, rev, previous)
	if err == nil && d.Cfg.PreviewNetwork != "" && e.Task != "" {
		safe, err = d.joinPreview(safe, proj)
	}
	if err != nil {
		return deployapi.Endpoint{}, err
	}
	file, err := d.Checkouts.Render(proj, safe)
	if err != nil {
		return deployapi.Endpoint{}, fmt.Errorf("composelocal: render: %w", err)
	}
	if _, err := d.compose(ctx, tree.Dir, proj, "--project-directory", tree.Dir, "-f", file, "up", "-d", "--build", "--wait", "--remove-orphans"); err != nil {
		return deployapi.Endpoint{}, &rolloutError{err}
	}
	return d.endpoint(ctx, proj, d.Cfg.PreviewNetwork != "" && e.Task != "")
}

// joinPreview attaches the entry service of a linted, rewritten recipe to the instance's
// preview network with its preview name. It runs after the lint, because that network is not
// the project's and the lint refuses foreign networks.
func (d *Deployer) joinPreview(rewritten []byte, proj string) ([]byte, error) {
	if len(proj) > 63 {
		return nil, fmt.Errorf("composelocal: %q is longer than a DNS label", proj)
	}
	host := proj + previewSuffix
	var cfg map[string]any
	if err := json.Unmarshal(rewritten, &cfg); err != nil {
		return nil, fmt.Errorf("composelocal: %w", err)
	}
	refuse := func(rule, detail string) error {
		return &RecipeError{Violations: []Violation{{Service: d.Cfg.Entry, Rule: rule, Detail: detail}}}
	}
	// Compose registers the service name on the network too: a dotted one could pose as another
	// preview's name.
	if strings.Contains(d.Cfg.Entry, ".") {
		return nil, refuse("preview entry name", "a dot would let it pose as another preview on the preview network")
	}
	services, _ := cfg["services"].(map[string]any)
	svc, ok := services[d.Cfg.Entry].(map[string]any)
	if !ok {
		return nil, refuse("preview entry", "the recipe has no such service")
	}
	if svc["network_mode"] != nil {
		return nil, refuse("preview entry network mode", "the worker cannot reach a preview that sets network_mode")
	}
	nets, _ := cfg["networks"].(map[string]any)
	if nets == nil {
		nets = map[string]any{}
	}
	if _, taken := nets[previewKey]; taken {
		return nil, &RecipeError{Violations: []Violation{{Service: "(top level) networks " + previewKey, Rule: "reserved network name", Detail: "the factory adds it"}}}
	}
	joined, _ := svc["networks"].(map[string]any)
	if joined == nil {
		// Without a networks key the service is on the project's default network; keep it there.
		joined = map[string]any{"default": nil}
		if _, ok := nets["default"]; !ok {
			nets["default"] = map[string]any{}
		}
	}
	joined[previewKey] = map[string]any{"aliases": []string{host}}
	svc["networks"] = joined
	nets[previewKey] = map[string]any{"name": d.Cfg.PreviewNetwork, "external": true}
	cfg["networks"] = nets
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("composelocal: %w", err)
	}
	return out, nil
}

// rolloutError is a failed `up` of a recipe that passed the lint: the build failed or the
// containers did not become healthy. For a release it is the revision's fault, which the
// conductor answers with a rollback.
type rolloutError struct{ err error }

func (r *rolloutError) Error() string        { return r.err.Error() }
func (r *rolloutError) Unwrap() error        { return r.err }
func (r *rolloutError) Is(target error) bool { return target == deployapi.ErrRolloutFailed }

// RecipeError says the recipe uses a setting the adapter refuses. It is a defect of the change
// that carries the recipe, not of the platform.
type RecipeError struct{ Violations []Violation }

// Is makes errors.Is(err, deployapi.ErrRefused) true.
func (r *RecipeError) Is(target error) bool { return target == deployapi.ErrRefused }

func (r *RecipeError) Error() string {
	var s []string
	for _, v := range r.Violations {
		s = append(s, v.String())
	}
	return "composelocal: the recipe is refused: " + strings.Join(s, "; ")
}

// rewrite adds what the adapter owns to a linted recipe: ports on loopback only, the limits and
// the labels. Everything else is the project's.
func (d *Deployer) rewrite(rendered []byte, rev, previous deployapi.Revision) ([]byte, error) {
	var cfg map[string]any
	if err := json.Unmarshal(rendered, &cfg); err != nil {
		return nil, fmt.Errorf("composelocal: %w", err)
	}
	services, _ := cfg["services"].(map[string]any)
	for name, raw := range services {
		svc, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("composelocal: service %q is not an object", name)
		}
		ports, _ := svc["ports"].([]any)
		for _, p := range ports {
			pm, ok := p.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("composelocal: service %q has a port the adapter cannot read; it would not be bound to loopback", name)
			}
			pm["host_ip"] = "127.0.0.1"
		}
		// The project's own limits stay when it set them; a service without one gets the tenant's
		// limit, else the default, so no preview runs without a ceiling.
		if svc["cpus"] == nil {
			svc["cpus"] = cmp.Or(d.Cfg.CPUs, defaultCPUs)
		}
		if svc["mem_limit"] == nil {
			svc["mem_limit"] = cmp.Or(d.Cfg.Memory, defaultMemory)
		}
		if svc["pids_limit"] == nil {
			svc["pids_limit"] = defaultPids
		}
		labels, _ := svc["labels"].(map[string]any)
		if labels == nil {
			labels = map[string]any{}
		}
		labels[labelRevision] = string(rev)
		if previous != "" {
			labels[labelPrevious] = string(previous)
		}
		svc["labels"] = labels
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("composelocal: %w", err)
	}
	return out, nil
}

// endpoint asks the engine where the entry service answers. Local is its port on the engine's
// loopback; with preview set, URL is its preview name on the preview network, which the worker
// reaches through the preview egress proxy.
func (d *Deployer) endpoint(ctx context.Context, proj string, preview bool) (deployapi.Endpoint, error) {
	if !serviceName.MatchString(d.Cfg.Entry) {
		return deployapi.Endpoint{}, fmt.Errorf("composelocal: %q is not a service name", d.Cfg.Entry)
	}
	out, err := d.compose(ctx, d.Work, proj, "ps", "--format", "json", d.Cfg.Entry)
	if err != nil {
		return deployapi.Endpoint{}, err
	}
	for _, c := range parsePS(out) {
		for _, p := range c.Publishers {
			if p.PublishedPort > 0 {
				local := fmt.Sprintf("http://127.0.0.1:%d", p.PublishedPort)
				if !preview || p.TargetPort <= 0 {
					return deployapi.Endpoint{URL: local, Local: local}, nil
				}
				return deployapi.Endpoint{URL: fmt.Sprintf("http://%s%s:%d", proj, previewSuffix, p.TargetPort), Local: local}, nil
			}
		}
	}
	return deployapi.Endpoint{}, fmt.Errorf("composelocal: service %q publishes no port; the preview has nothing to open", d.Cfg.Entry)
}

// Down removes the stack and its volumes; a stack that is not there is not an error.
func (d *Deployer) Down(ctx context.Context, e deployapi.EnvRef) error {
	if e.Task == "" {
		return fmt.Errorf("composelocal: production is not taken down; it changes by release or rollback: %w", deployapi.ErrUnsupported)
	}
	proj, err := d.project(e)
	if err != nil {
		return err
	}
	_, err = d.compose(ctx, d.Work, proj, "down", "--volumes", "--remove-orphans")
	return err
}

// Release brings the environment up at rev and returns the revision that was live before.
func (d *Deployer) Release(ctx context.Context, e deployapi.EnvRef, rev deployapi.Revision) (deployapi.Released, error) {
	prod, err := d.target(e)
	if err != nil {
		return deployapi.Released{}, err
	}
	cur, err := d.Status(ctx, prod)
	if err != nil {
		return deployapi.Released{}, err
	}
	// Only a healthy revision is a way back: a half-upgraded stack must not become the rollback target.
	previous := cur.Previous
	if cur.State == deployapi.EnvHealthy && cur.Revision != rev {
		previous = cur.Revision
	}
	if _, err := d.up(ctx, prod, rev, previous); err != nil {
		if errors.Is(err, deployapi.ErrRolloutFailed) {
			return deployapi.Released{Revision: rev, Previous: previous}, err
		}
		return deployapi.Released{}, err
	}
	return deployapi.Released{Revision: rev, Previous: previous}, nil
}

// Rollback brings the environment up at the earlier revision.
func (d *Deployer) Rollback(ctx context.Context, e deployapi.EnvRef, to deployapi.Revision) error {
	env, err := d.target(e)
	if err != nil {
		return err
	}
	_, err = d.up(ctx, env, to, "")
	return err
}

// target is the environment a release or rollback changes: one of this tenant's, never a preview.
func (d *Deployer) target(e deployapi.EnvRef) (deployapi.EnvRef, error) {
	if e.Task != "" {
		return deployapi.EnvRef{}, fmt.Errorf("composelocal: a preview is not released: %w", deployapi.ErrUnsupported)
	}
	return deployapi.EnvRef{Tenant: d.Cfg.Tenant, Env: e.Env}, nil
}

// Smoke checks that every container is healthy, then runs the project's own check with the
// entry URL in $NS_URL.
func (d *Deployer) Smoke(ctx context.Context, e deployapi.EnvRef) (deployapi.SmokeResult, error) {
	st, err := d.Status(ctx, e)
	if err != nil {
		return deployapi.SmokeResult{}, err
	}
	if st.State != deployapi.EnvHealthy {
		return deployapi.SmokeResult{Detail: "the environment is " + string(st.State)}, nil
	}
	if d.Cfg.Smoke == "" {
		return deployapi.SmokeResult{OK: true}, nil
	}
	proj, err := d.project(e)
	if err != nil {
		return deployapi.SmokeResult{}, err
	}
	tree, done, err := d.Checkouts.Checkout(ctx, e, st.Revision)
	if err != nil {
		return deployapi.SmokeResult{}, fmt.Errorf("composelocal: checkout %s: %w", st.Revision, err)
	}
	defer done()
	ep, err := d.endpoint(ctx, proj, false)
	if err != nil {
		return deployapi.SmokeResult{}, err
	}
	out, err := d.Exec.Run(ctx, tree.Main, []string{"NS_URL=" + ep.Local}, "sh", "-c", d.Cfg.Smoke)
	if err != nil {
		return deployapi.SmokeResult{Detail: tail(string(out), err)}, nil
	}
	return deployapi.SmokeResult{OK: true}, nil
}

// Status reads the containers of the environment and their labels.
func (d *Deployer) Status(ctx context.Context, e deployapi.EnvRef) (deployapi.EnvStatus, error) {
	proj, err := d.project(e)
	if err != nil {
		return deployapi.EnvStatus{}, err
	}
	out, err := d.Exec.Run(ctx, d.Work, nil, "docker", "ps", "-a", "--filter", "label=com.docker.compose.project="+proj, "--format", "json")
	if err != nil {
		return deployapi.EnvStatus{}, fmt.Errorf("docker ps: %w", err)
	}
	return statusOf(parsePS(out)), nil
}

func tail(out string, err error) string {
	out = strings.TrimSpace(out)
	if r := []rune(out); len(r) > 400 {
		out = "…" + string(r[len(r)-400:])
	}
	if out == "" {
		return err.Error()
	}
	return out
}
