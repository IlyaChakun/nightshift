package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"go.yaml.in/yaml/v3"
)

// Promotion modes of an environment (design section 17, "Environments and promotion").
const (
	PromoteAuto   = "auto"
	PromoteButton = "button"
)

// LegacyEnvironment is the name of the one environment that a project's `capabilities.release`
// reads as when its tenant lists no environments: deployed right after the merge, as before
// environments existed.
const LegacyEnvironment = "release"

// Environment is one entry of `environments` in tenant.yaml: where a merged revision of main
// is deployed, in list order (ADR 0037). The owner's layer: a project cannot add one, a secret
// name or a host, or turn a button into auto.
type Environment struct {
	Name       string   `yaml:"name"`
	Promote    string   `yaml:"promote"`
	Production bool     `yaml:"production"`
	Secrets    []string `yaml:"secrets"`
	Hosts      []string `yaml:"hosts"`
}

// Target is how a project deploys one environment: `environments.<name>` in project.yaml, or
// its `capabilities` block for a project that predates environments.
type Target struct {
	Release  *Capability `yaml:"release"`
	Rollback *Capability `yaml:"rollback"`
	Smoke    *Capability `yaml:"smoke"`
	Secrets  []string    `yaml:"secrets"`
	Hosts    []string    `yaml:"hosts"`
}

// Stage is an environment of the tenant with the project's target for it. A nil Target means
// the project has no recipe for the environment yet: promotion stops before it.
type Stage struct {
	Environment
	Target *Target
}

// Stages resolves a tenant's environments against a project.yaml that already passed the
// schema, in promotion order. A project without `environments` gives its `capabilities.release`
// to the tenant's first environment, or, when the tenant lists none, to one auto environment
// named LegacyEnvironment. A project with no release at all has no stages. Errors name every
// reference the schemas cannot see: an environment the tenant does not list, and a secret name
// or host outside that environment's list.
func Stages(t Tenant, project []byte) ([]Stage, error) {
	var doc struct {
		Capabilities *Capabilities     `yaml:"capabilities"`
		Environments map[string]Target `yaml:"environments"`
	}
	if err := yaml.Unmarshal(project, &doc); err != nil {
		return nil, fmt.Errorf("config: project environments: %w", err)
	}
	envs := t.Environments
	targets := doc.Environments
	if targets == nil && doc.Capabilities != nil && doc.Capabilities.Release != nil {
		c := doc.Capabilities
		if len(envs) == 0 {
			envs = []Environment{{Name: LegacyEnvironment, Promote: PromoteAuto}}
		}
		targets = map[string]Target{envs[0].Name: {Release: c.Release, Rollback: c.Rollback, Smoke: c.Smoke}}
	}
	if len(targets) == 0 {
		return nil, nil
	}
	if err := targetErrors(t.Name, envs, targets); err != nil {
		return nil, err
	}
	out := make([]Stage, 0, len(envs))
	for _, e := range envs {
		st := Stage{Environment: e}
		if tg, ok := targets[e.Name]; ok {
			st.Target = &tg
		}
		out = append(out, st)
	}
	return out, nil
}

// targetErrors names every target for an environment the tenant does not list, and every secret
// name or host outside that environment's list.
func targetErrors(tenant string, envs []Environment, targets map[string]Target) error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(targets)) {
		i := slices.IndexFunc(envs, func(e Environment) bool { return e.Name == name })
		if i < 0 {
			errs = append(errs, fmt.Errorf("environment %q: tenant %s does not list it; the tenant's environments are %v", name, tenant, envNames(envs)))
			continue
		}
		errs = append(errs, outside(name, "secret", targets[name].Secrets, envs[i].Secrets)...)
		errs = append(errs, outside(name, "host", targets[name].Hosts, envs[i].Hosts)...)
	}
	return errors.Join(errs...)
}

func outside(env, what string, used, allowed []string) []error {
	var errs []error
	for _, u := range used {
		if !slices.Contains(allowed, u) {
			errs = append(errs, fmt.Errorf("environment %q: %s %s is not in the tenant's list for it", env, what, u))
		}
	}
	return errs
}

// ErrTargetsNotDeployed means a project gives its deploy targets under `environments`, which
// the conductor does not deploy yet (plan item E3 in docs/plan/environments/README.md): until
// then such a project keeps its release in `capabilities.release`, which goes to the tenant's
// first environment.
var ErrTargetsNotDeployed = errors.New("config: deploy targets under environments are not deployed until promotion is built (plan item E3); keep the release in capabilities.release")

// HasEnvironmentTargets reports whether a project.yaml gives targets under `environments`.
func HasEnvironmentTargets(project []byte) bool {
	var doc struct {
		Environments map[string]yaml.Node `yaml:"environments"`
	}
	return yaml.Unmarshal(project, &doc) == nil && len(doc.Environments) > 0
}

// environmentErrors checks what the schema cannot: environment names are unique in a tenant.
func (t Tenant) environmentErrors() []error {
	var errs []error
	seen := map[string]bool{}
	for _, e := range t.Environments {
		if seen[e.Name] {
			errs = append(errs, fmt.Errorf("tenant %s: environment %q is listed twice", t.Name, e.Name))
		}
		seen[e.Name] = true
	}
	return errs
}

func envNames(envs []Environment) []string {
	out := make([]string, 0, len(envs))
	for _, e := range envs {
		out = append(out, e.Name)
	}
	return out
}
