package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/ilyachakun/nightshift/internal/adapters/github"
	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/customization/onboard"
	"github.com/ilyachakun/nightshift/internal/customization/stack"
)

var tenantName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// tenantCmd handles `nightshift tenant`: discovery, initialization (the pull request with
// what the project lacks, and the tenant file) and the doctor.
func tenantCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "doctor" {
		return tenantDoctor(args[1:], stdout, stderr)
	}
	if len(args) == 0 || args[0] != "init" {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant: usage: tenant init <name> --discover --repo-dir <checkout> | tenant init <name> --repo-dir <checkout> [--open-pr owner/repo] | tenant doctor <name> --repo-dir <checkout>")
		return exitUsage
	}
	fs := flag.NewFlagSet("tenant init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	discover := fs.Bool("discover", false, "read the repository and write drafts into the onboarding directory")
	repoDir := fs.String("repo-dir", "", "checkout of the tenant's repository (read only)")
	onboarding := fs.String("onboarding", "", "the drafts; default tenants/<name>/onboarding")
	out := fs.String("out", "", "--discover: where the drafts go (default: --onboarding); init: where the pull request's files go (default tenants/<name>/pr)")
	tenantFile := fs.String("tenant-file", "", "where tenant.yaml goes; default tenants/<name>/tenant.yaml (an existing different file gets tenant.yaml.proposed beside it)")
	openPR := fs.String("open-pr", "", "init: owner/repo to open the onboarding draft pull request in")
	base := fs.String("base", "main", "base branch of the pull request")
	stacksDir := fs.String("stacks", "stacks", "stack packs that tell which stacks the repository uses; a missing directory means a built-in list")
	secrets := fs.String("secrets", config.DefaultSecretsDir, "directory with compose secrets (the GitHub App or github_token)")
	instance := fs.String("config", "/etc/nightshift", "init: directory with instance.yaml, for its code_host; without that file the host is github.com")
	rest := args[1:]
	if len(rest) == 0 {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant init: the tenant name is missing")
		return exitUsage
	}
	name := rest[0]
	if err := fs.Parse(rest[1:]); err != nil {
		return exitUsage
	}
	if !tenantName.MatchString(name) {
		_, _ = fmt.Fprintf(stderr, "nightshift tenant init: %q is not a tenant name (lowercase letters, digits, dashes)\n", name)
		return exitUsage
	}
	if *repoDir == "" {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant init: --repo-dir is required")
		return exitUsage
	}
	if *onboarding == "" {
		*onboarding = filepath.Join("tenants", name, "onboarding")
	}
	packs, err := loadStacks(*stacksDir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant init:", err)
		return exitFailure
	}
	if *discover {
		if *openPR != "" {
			_, _ = fmt.Fprintf(stderr, "nightshift tenant init: the pull request comes after the interview: run the onboard-tenant skill, then `nightshift tenant init %s --repo-dir <checkout> --open-pr %s`\n", name, *openPR)
			return exitUsage
		}
		dest := *out
		if dest == "" {
			dest = *onboarding
		}
		return tenantDiscover(name, *repoDir, dest, packs, stdout, stderr)
	}
	if *out == "" {
		*out = filepath.Join("tenants", name, "pr")
	}
	if *tenantFile == "" {
		*tenantFile = filepath.Join("tenants", name, "tenant.yaml")
	}
	return tenantInitialize(initOpts{name: name, repoDir: *repoDir, onboarding: *onboarding, out: *out, tenantFile: *tenantFile,
		openPR: *openPR, base: *base, secrets: *secrets, instance: *instance, packs: packs}, stdout, stderr)
}

type initOpts struct {
	name, repoDir, onboarding, out, tenantFile, openPR, base, secrets, instance string
	packs                                                                       stack.Packs
}

// tenantInitialize is step 6: validate the drafts, write the files, open the pull request.
func tenantInitialize(o initOpts, stdout, stderr io.Writer) int {
	res, problems := onboard.Initialize(os.DirFS(o.repoDir), os.DirFS(o.onboarding), config.NewValidator(), slices.Sorted(maps.Keys(o.packs)), o.name)
	for _, p := range problems {
		_, _ = fmt.Fprintln(stderr, p)
	}
	if onboard.HasErrors(problems) {
		_, _ = fmt.Fprintf(stderr, "nightshift tenant init: fix the drafts in %s (skill onboard-tenant) and run it again\n", o.onboarding)
		return exitFailure
	}
	if err := writeInit(res, o.out, o.tenantFile, stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant init:", err)
		return exitFailure
	}
	if o.openPR != "" {
		ref, err := proposeOnboarding(res, o)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "nightshift tenant init:", err)
			return exitFailure
		}
		_, _ = fmt.Fprintf(stdout, "opened draft pull request #%d in %s\n", ref.Number, o.openPR)
	}
	_, _ = fmt.Fprint(stdout, onboard.NextSteps(res, o.name))
	return exitOK
}

// proposeOnboarding opens the pull request with the tenant's own github_token when it has
// one, else the instance's GitHub App, else its token (design section 17, "Secrets").
func proposeOnboarding(res onboard.Init, o initOpts) (codehost.PRRef, error) {
	sec := config.Secrets{Dir: o.secrets}
	ctx := context.Background()
	host, err := codeHostIn(o.instance)
	if err != nil {
		return codehost.PRRef{}, err
	}
	open := func(token string, forge codehost.PullRequests) (codehost.PRRef, error) {
		return openOnboardingPR(ctx, onboardPR{
			Repo: o.openPR, Base: o.base, Remote: host.Remote(o.openPR), Token: token,
			Files: res.Files, Body: onboard.PRBody(res), Forge: forge,
		})
	}
	own, err := tenantToken(sec, o.name)
	if err != nil {
		return codehost.PRRef{}, err
	}
	if own != "" {
		return open(own, &github.Client{BaseURL: host.API(), Token: own})
	}
	acc, err := githubAccess(sec, host)
	if err != nil {
		return codehost.PRRef{}, err
	}
	if acc == nil {
		return codehost.PRRef{}, errors.New("no tenant github_token, GitHub App or github_token in " + o.secrets)
	}
	auth, err := acc.git(ctx, o.openPR)
	if err != nil {
		return codehost.PRRef{}, err
	}
	return open(auth.Token, acc.forge)
}

// codeHostIn reads the code host of the instance in dir. A missing instance.yaml (a person's
// laptop) means github.com; one that exists must load, so an instance with its own forge never
// sends its token to github.com.
func codeHostIn(dir string) (config.CodeHost, error) {
	if _, err := os.Stat(filepath.Join(dir, "instance.yaml")); err != nil {
		return config.CodeHost{}, nil //nolint:nilerr // no instance.yaml: the default host
	}
	inst, err := config.LoadInstance(config.NewValidator(), dir)
	if err != nil {
		return config.CodeHost{}, err
	}
	return inst.CodeHost, nil
}

// tenantDiscover is step 4: drafts from the repository, without a model.
func tenantDiscover(name, repoDir, dest string, packs stack.Packs, stdout, stderr io.Writer) int {
	rep := onboard.Discover(os.DirFS(repoDir), name, packs)
	project, err := rep.ProjectYAML()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant init:", err)
		return exitFailure
	}
	if err := writeFiles(dest, map[string][]byte{"project.yaml": project, "gaps.md": []byte(rep.GapsMD())}); err != nil {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant init:", err)
		return exitFailure
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s and %s; next: run the onboard-tenant skill on them\n",
		filepath.Join(dest, "project.yaml"), filepath.Join(dest, "gaps.md"))
	return exitOK
}

// writeInit writes the pull request's files and the hand-committed ones under out, and puts
// tenant.yaml in place; an existing different tenant file is kept and the new one goes beside
// it as tenant.yaml.proposed.
func writeInit(res onboard.Init, out, tenantFile string, stdout io.Writer) error {
	all := maps.Clone(res.Files)
	maps.Copy(all, res.Manual)
	if err := writeFiles(out, all); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "wrote the pull request's files into %s\n", out)
	target := tenantFile
	if old, err := os.ReadFile(tenantFile); err == nil && !bytes.Equal(old, res.Tenant) { //nolint:gosec // the owner chooses the path on the command line
		target = tenantFile + ".proposed"
	}
	if err := writeFiles(filepath.Dir(target), map[string][]byte{filepath.Base(target): res.Tenant}); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s\n", target)
	return nil
}

// writeFiles writes each file below dir, making its directories.
func writeFiles(dir string, files map[string][]byte) error {
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// tenantDoctor runs the connection check of design section 17, step 7.
func tenantDoctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tenant doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("config", "/etc/nightshift", "directory with instance.yaml")
	secrets := fs.String("secrets", config.DefaultSecretsDir, "directory with compose secrets")
	repoDir := fs.String("repo-dir", "", "checkout of the tenant's repository (read only)")
	stacksDir := fs.String("stacks", "stacks", "stack packs; a missing directory means the built-in toolchain list")
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant doctor: the tenant name is missing")
		return exitUsage
	}
	name := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		return exitUsage
	}
	if *repoDir == "" {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant doctor: --repo-dir is required")
		return exitUsage
	}
	v := config.NewValidator()
	inst, err := config.LoadInstance(v, *dir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant doctor:", err)
		return exitFailure
	}
	t, ok := inst.Tenants[name]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "nightshift tenant doctor: instance %s has no tenant %q\n", inst.Name, name)
		return exitFailure
	}
	packs, err := loadStacks(*stacksDir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "nightshift tenant doctor:", err)
		return exitFailure
	}
	sec := config.Secrets{Dir: *secrets}
	rs := onboard.Doctor{
		Packs: packs, Tenant: t, Repo: os.DirFS(*repoDir), Validator: v,
		Secret: func(n string) error { _, err := sec.Read(n); return err },
		Look:   func(n string) error { _, err := exec.LookPath(n); return err },
	}.Run()
	_, _ = fmt.Fprint(stdout, onboard.Format(rs))
	if onboard.Failed(rs) {
		return exitFailure
	}
	return exitOK
}
