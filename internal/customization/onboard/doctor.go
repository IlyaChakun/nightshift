package onboard

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/customization/stack"
)

// Status of one check.
type Status string

// Statuses: a failed check blocks the connection, a warning only informs the owner's choice
// of review mode (design section 17, step 7).
const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
)

// Result is one line of the doctor's report.
type Result struct {
	Name   string
	Status Status
	Detail string
	Fix    string
}

// Doctor checks that a tenant can be connected: the project file, the tools the worker
// needs, the secrets, and how ready the repository is for agents.
type Doctor struct {
	Tenant config.Tenant
	Repo   fs.FS
	// Secret reads one secret of the instance; an error means it is missing or unreadable.
	Secret func(name string) error
	// Look finds an executable on the worker's PATH.
	Look      func(name string) error
	Validator *config.Validator
	// Packs are the stack packs; without them the doctor knows only a built-in list.
	Packs stack.Packs
}

// toolchains is what the worker needs to run a stack's verify command.
var toolchains = map[string][]string{"go": {"go"}, "python": {"python3"}, "ts": {"node"}, "js": {"node"}}

// Run returns the report. Failures come first in the order of the steps; the readiness
// warnings follow.
func (d Doctor) Run() []Result {
	var out []Result
	if sub, err := fs.Sub(d.Repo, ".nightshift/stacks"); err == nil {
		// The project's own packs count: a language without a factory pack is covered by one.
		if over, replaced, err := stack.Overlay(d.Packs, sub); err != nil {
			out = append(out, Result{"project stack packs", Fail, err.Error(), "fix `.nightshift/stacks/<name>/pack.yaml` against schemas/stack-pack.json"})
		} else {
			d.Packs = over
			for _, name := range replaced {
				out = append(out, Result{"stack pack " + name, Warn, "the project's own pack replaces the factory's, so the factory's checks for it do not run", "keep the factory's tools in the project pack, or delete the pack to use the factory's"})
			}
		}
	}
	project, ok := d.project(&out)
	out = append(out, d.tools(project, ok)...)
	if ok {
		out = append(out, d.ci(project))
		out = append(out, d.environments()...)
	}
	out = append(out, d.secrets()...)
	out = append(out, d.privateFiles()...)
	return append(out, d.readiness(project)...)
}

// environments checks each deploy target against the tenant's environments and the deployer: a
// target for an environment the tenant does not list, a secret name or host outside its list, a
// release the deployer cannot run (only `compose-local` with a recipe today, as `nightshift serve`
// wires it), or a recipe missing from the checkout fails. An environment without a target, and a
// `smoke` or `rollback` command, which the deployer does not run yet, are warnings (ADR 0037).
func (d Doctor) environments() []Result {
	doc, err := fs.ReadFile(d.Repo, ".nightshift/project.yaml")
	if err != nil {
		return nil // project() already failed on it
	}
	stages, err := config.Stages(d.Tenant, doc)
	if err != nil {
		return []Result{{"environments", Fail, err.Error(), "list the environment, secret name or host in tenant.yaml (the owner's layer), or remove it from project.yaml"}}
	}
	caps, err := config.ParseCapabilities(doc)
	if err != nil && !errors.Is(err, config.ErrNoCapabilities) {
		return []Result{{"environments", Fail, err.Error(), "fix the YAML"}}
	}
	out := make([]Result, 0, len(stages))
	for _, st := range stages {
		out = append(out, d.target(caps, st)...)
	}
	return out
}

func (d Doctor) target(caps config.Capabilities, st config.Stage) []Result {
	name := "environment " + st.Name
	tg := st.Target
	if tg == nil {
		return []Result{{name, Warn, "project.yaml has no deploy target for it: promotion stops before it", "add `environments." + st.Name + "` to project.yaml (Lead skill add-environment plans it)"}}
	}
	recipe, ok := caps.Recipe(tg.Release)
	if !ok {
		return []Result{{name, Fail, "the deployer cannot run this release: it runs `kind: compose-local` with a recipe file (or the compose-local preview's) and nothing else yet", "give the target `release: { kind: compose-local, file: <recipe> }`"}}
	}
	if !exists(d.Repo, path.Clean(recipe)) {
		return []Result{{name, Fail, "the recipe is not in the checkout: " + recipe, "commit the recipe, or fix its path in project.yaml"}}
	}
	out := []Result{{Name: name, Status: OK, Detail: "deploys with " + recipe}}
	if tg.Smoke != nil || tg.Rollback != nil {
		out = append(out, Result{name + " commands", Warn, "`smoke` and `rollback` are recorded but not run: the recipe's health checks gate the release, and a failed one returns to the revision before by itself", "put the health check into the recipe as a compose `healthcheck` of the entry service"})
	}
	return out
}

// privateLooking are files that usually hold one person's local context or secrets; in a public
// repository anyone reads them, and agents read them as instructions.
var privateLooking = []string{"CLAUDE.local.md", "AGENTS.local.md", ".claude/settings.local.json", ".env", ".env.local", "id_rsa", "id_ed25519", ".npmrc", ".netrc"}

// privateFiles warns about files in the checkout that look personal. It cannot see whether the
// repository is public, so it says what to check.
func (d Doctor) privateFiles() []Result {
	var found []string
	for _, f := range privateLooking {
		if exists(d.Repo, f) {
			found = append(found, f)
		}
	}
	if len(found) == 0 {
		return nil
	}
	return []Result{{"personal files", Warn, "in the checkout: " + strings.Join(found, ", ") + "; if they are committed, anyone who can read the repository reads them", "remove them from the repository (and its history if they held a secret), or keep the repository private"}}
}

// Failed reports whether any check failed.
func Failed(rs []Result) bool {
	return slices.ContainsFunc(rs, func(r Result) bool { return r.Status == Fail })
}

type projectFile struct {
	Stack        []string `yaml:"stack"`
	Verify       string   `yaml:"verify"`
	Instructions []string `yaml:"instructions"`
	Tests        struct {
		CI *string `yaml:"ci"`
	} `yaml:"tests"`
}

func (d Doctor) project(out *[]Result) (projectFile, bool) {
	var p projectFile
	doc, err := fs.ReadFile(d.Repo, ".nightshift/project.yaml")
	if err != nil {
		*out = append(*out, Result{"project.yaml", Fail, "`.nightshift/project.yaml` is missing", "run `nightshift tenant init <name> --discover` and the onboard-tenant skill, then merge the PR"})
		return p, false
	}
	if err := d.Validator.ValidateYAML(config.KindProject, doc); err != nil {
		*out = append(*out, Result{"project.yaml", Fail, err.Error(), "fix the file against schemas/project.json"})
		return p, false
	}
	if err := yaml.Unmarshal(doc, &p); err != nil {
		*out = append(*out, Result{"project.yaml", Fail, err.Error(), "fix the YAML"})
		return p, false
	}
	var bad []string
	for _, pr := range ValidateProject(d.Repo, d.Validator, nil, "") {
		if !pr.Warning {
			bad = append(bad, pr.File+": "+pr.Message)
		}
	}
	if len(bad) > 0 {
		*out = append(*out, Result{"project.yaml", Fail, strings.Join(bad, "; "), "add the missing files (the blast radius file too) in the onboarding pull request: `nightshift tenant init <name>`"})
		return p, false
	}
	*out = append(*out, Result{Name: "project.yaml", Status: OK, Detail: "valid"})
	return p, true
}

func (d Doctor) tools(p projectFile, ok bool) []Result {
	if !ok {
		return nil
	}
	out := d.stacksWithoutPacks(p)
	var need []string
	if file := d.toolchainFile(); file != "" {
		// The worker has no language toolchain of its own: mise installs the pinned one before each job.
		out = append(out, Result{Name: "toolchain", Status: OK, Detail: "pinned by " + file + "; mise installs it before each job"})
		out = append(out, d.toolchainLock(file)...)
		need = append(need, "mise")
		if first := strings.Fields(p.Verify); len(first) > 0 && first[0] == "make" {
			need = append(need, "make")
		}
	} else {
		for _, s := range p.Stack {
			if pack, ok := d.Packs[s]; ok {
				need = append(need, pack.Toolchain...)
			} else {
				need = append(need, toolchains[s]...)
			}
		}
		if first := strings.Fields(p.Verify); len(first) > 0 {
			need = append(need, first[0])
		}
	}
	slices.Sort(need)
	for _, tool := range slices.Compact(need) {
		if err := d.Look(tool); err != nil {
			out = append(out, Result{"tool " + tool, Fail, "the worker image cannot run `" + tool + "`", "pin the toolchain in `mise.toml` (the worker carries no language toolchain of its own) or add it to the worker image"})
		} else {
			out = append(out, Result{Name: "tool " + tool, Status: OK, Detail: "found"})
		}
	}
	return out
}

// toolchainLock warns when a mise config has no lockfile: the tool archives then carry no
// checksum pin (ADR 0030). mise reads `mise.lock` for both `mise.toml` and `.mise.toml`, never a
// `.mise.lock`; a `.tool-versions` alone gets no lockfile from mise, so it is not warned.
func (d Doctor) toolchainLock(file string) []Result {
	if file == ".tool-versions" || exists(d.Repo, "mise.lock") {
		return nil
	}
	return []Result{{"toolchain lock", Warn, "no mise.lock: tool downloads are not pinned by checksum", "run `mise lock --platform linux-x64,linux-arm64` plus your own machine's platform and commit `mise.lock`"}}
}

// toolchainFiles are the files that pin a project's toolchain for mise.
var toolchainFiles = []string{"mise.toml", ".mise.toml", ".tool-versions"}

// toolchainFile returns the first file in the repository root that pins a toolchain, or "".
func (d Doctor) toolchainFile() string {
	for _, f := range toolchainFiles {
		if _, err := fs.Stat(d.Repo, f); err == nil {
			return f
		}
	}
	return ""
}

// stacksWithoutPacks warns about a stack that no pack covers: it still runs, on `verify` alone.
func (d Doctor) stacksWithoutPacks(p projectFile) []Result {
	if len(d.Packs) == 0 {
		return nil
	}
	var out []Result
	for _, s := range p.Stack {
		pack, ok := d.Packs[s]
		switch {
		case !ok:
			out = append(out, Result{"stack " + s, Warn, "no stack pack: patches are checked by `verify` alone", "make `verify` cover this stack's tests and linters, or add a pack in `.nightshift/stacks/" + s + "/pack.yaml`"})
		// The runner looks in the root and in each top-level directory, so the doctor does too: a
		// project with go.mod in api/ and tsconfig.json in web/ has both stacks (Mac live check, 2026-12-03).
		case len(pack.Detect) > 0 && len(stack.Dirs(d.Repo, pack.Detect, pack.DetectUnless)) == 0:
			out = append(out, Result{"stack " + s, Warn, "none of " + strings.Join(pack.Detect, ", ") + " is in the repository root or a top-level directory: the pack's checks run once a patch adds one", "list only stacks the project has, or keep it if the first task adds them"})
		}
	}
	return out
}

// ci fails without a CI system: the conductor waits until a check other than its own
// reports on the pull request, so a task in such a repository never leaves checks.
func (d Doctor) ci(p projectFile) Result {
	switch {
	case HasCI(d.Repo):
		return Result{Name: "CI", Status: OK, Detail: "workflow files found"}
	case p.Tests.CI != nil && *p.Tests.CI != "":
		return Result{"CI", Warn, "no workflow files; `tests.ci` names " + *p.Tests.CI, "make sure it reports a check or a commit status on every pull request"}
	}
	return Result{"CI", Fail, "no CI: the factory waits until a check reports, so every task would wait in checks", "commit the CI workflow that `nightshift tenant init <name>` writes (the factory's App may not push workflows)"}
}

func (d Doctor) secrets() []Result {
	need := []string{"github_token"}
	if a := d.Tenant.Chat.Adapter; a != "" && a != "github-only" && a != "inbox" { // the inbox lives in the book: no chat tokens
		need = append(need, "chat_bot_token", "chat_app_token")
	}
	var out []Result
	for _, name := range need {
		if err := d.Secret(name); err != nil {
			out = append(out, Result{"secret " + name, Fail, err.Error(), "put the value into the secrets directory by hand (docs/secrets.md)"})
		} else {
			out = append(out, Result{Name: "secret " + name, Status: OK, Detail: "readable"})
		}
	}
	return out
}

// readiness is the agent readiness report: what exists that agents can lean on, and what
// to add. It never fails; it informs the choice of review mode.
func (d Doctor) readiness(p projectFile) []Result {
	has := func(names ...string) bool {
		return slices.ContainsFunc(names, func(n string) bool { _, err := fs.Stat(d.Repo, n); return err == nil })
	}
	var configs int
	for _, f := range toolConfigs {
		if has(f) {
			configs++
		}
	}
	items := []struct {
		name    string
		present bool
		fix     string
	}{
		{"build and tests", p.Verify != "", "set `verify` in project.yaml to one command that builds and tests"},
		{"linters and types", configs > 0, "add the stack's linter and type checker configs; `standards sync` can propose them"},
		{"project instructions", has("AGENTS.md", "CLAUDE.md", ".github/copilot-instructions.md"), "add a short AGENTS.md (an index, about 100 lines)"},
		{"how we work", has(HowWeWork) && slices.Contains(p.Instructions, HowWeWork), "run the onboard-tenant skill's \"how we work\" interview, commit its answers as " + HowWeWork + " and list it in project.yaml `instructions`"},
		{"reproducible dev environment", has("mise.toml", ".tool-versions", ".devcontainer/devcontainer.json", "flake.nix", "Dockerfile"), "pin tool versions (mise.toml or a devcontainer)"},
		{"security checks", has(".gitleaks.toml", ".github/dependabot.yml", "SECURITY.md"), "add secret scanning and dependency updates"},
	}
	var out []Result
	for _, it := range items {
		if it.present {
			out = append(out, Result{Name: "ready: " + it.name, Status: OK, Detail: "present"})
		} else {
			out = append(out, Result{"ready: " + it.name, Warn, "missing", it.fix})
		}
	}
	return out
}

// Format renders the report for a terminal.
func Format(rs []Result) string {
	var b strings.Builder
	for _, r := range rs {
		mark := map[Status]string{OK: "ok  ", Warn: "warn", Fail: "FAIL"}[r.Status]
		fmt.Fprintf(&b, "%s  %s", mark, r.Name)
		if r.Detail != "" {
			fmt.Fprintf(&b, ": %s", r.Detail)
		}
		if r.Fix != "" && r.Status != OK {
			fmt.Fprintf(&b, "\n      fix: %s", r.Fix)
		}
		b.WriteString("\n")
	}
	return b.String()
}
