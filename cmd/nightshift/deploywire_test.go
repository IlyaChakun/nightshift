package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/deploy/remote"
	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/control/train"
	"github.com/ilyachakun/nightshift/internal/control/trustedgit"
	"github.com/ilyachakun/nightshift/internal/customization/config"
)

func TestSpecFor(t *testing.T) {
	t.Parallel()
	doc := `capabilities:
  merge_train: true
  preview: {kind: compose-local, file: deploy/compose.yaml, entry: web, limits: {cpus: 1, memory: 512m}}
  release: {kind: compose-local}
  smoke: ./smoke.sh
`
	caps, err := config.ParseCapabilities([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		op   string
		want bool
	}{{"preview", true}, {"release", true}} {
		spec, ok := specFor(caps, tc.op, "main")
		if ok != tc.want || spec.File != "deploy/compose.yaml" || spec.Entry != "web" || spec.Memory != "512m" || spec.Smoke != "" || spec.Base != "main" {
			t.Errorf("%s: spec = %+v, %v", tc.op, spec, ok)
		}
	}
	// A script adapter cannot be served by the compose-local deployer.
	script, _ := config.ParseCapabilities([]byte("capabilities:\n  merge_train: true\n  release: make deploy\n  preview: null\n"))
	if _, ok := specFor(script, "release", "main"); ok {
		t.Error("a script release must not go to the compose-local deployer")
	}
	if _, ok := specFor(script, "preview", "main"); ok {
		t.Error("no preview capability, no preview")
	}
}

// TestRunnerReadsTheProjectFromTheBaseBranch covers the path that a branch name used to break:
// the project file is read at the resolved base commit of a fresh mirror.
func TestRunnerReadsTheProjectFromTheBaseBranch(t *testing.T) {
	t.Parallel()
	origin := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "init.defaultBranch=main"}, args...)...) //nolint:gosec // a test helper
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(origin, "init", "-q")
	if err := os.MkdirAll(filepath.Join(origin, ".nightshift"), 0o750); err != nil {
		t.Fatal(err)
	}
	doc := "capabilities:\n  merge_train: true\n  preview: {kind: compose-local, file: deploy/compose.yaml, entry: web}\n  release: {kind: compose-local}\n"
	if err := os.WriteFile(filepath.Join(origin, ".nightshift", "project.yaml"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	git(origin, "add", "-A")
	git(origin, "commit", "-q", "-m", "init")

	c := &dispatch.Conductor{Git: &trustedgit.Git{Dir: t.TempDir()}, Remote: func(string) string { return origin }, Train: &train.Train{}}
	w := &deployWire{url: "http://deployer:8083", c: c, tenant: config.Tenant{Name: "example-solo"}}
	if run, ok, err := w.runner(t.Context(), "example/app"); err != nil || !ok || run == nil {
		t.Errorf("preview: runner = %v, %v, %v", run, ok, err)
	}
	if st, err := w.stages(t.Context(), "example/app"); err != nil || len(st) != 1 || st[0].Runner == nil || st[0].Env != "" || !st[0].Auto {
		t.Errorf("release: stages = %+v, %v; want the single release target", st, err)
	}
	for _, tc := range []struct{ name, release, url string }{
		{"recipe", "{kind: compose-local}", "http://deployer:8083"},
		{"adapter", "make deploy", "http://deployer:8083"},
		{"service", "{kind: compose-local, file: deploy/compose.yaml}", ""},
	} {
		if err := os.WriteFile(filepath.Join(origin, ".nightshift", "project.yaml"), []byte("capabilities:\n  release: "+tc.release+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		git(origin, "commit", "-qam", tc.name)
		w.url = tc.url
		w.install()
		if _, err := c.Train.Releases(t.Context(), "example/app"); err == nil {
			t.Errorf("%s: a configured release needs a usable adapter, recipe and service", tc.name)
		}
	}
}

// A project file without `capabilities` has no deploy targets; it must not stall the task.
func TestARunnerForAProjectWithoutCapabilitiesIsOff(t *testing.T) {
	t.Parallel()
	origin := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "init.defaultBranch=main"}, args...)...) //nolint:gosec // a test helper
		cmd.Dir = origin
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	if err := os.MkdirAll(filepath.Join(origin, ".nightshift"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(origin, ".nightshift", "project.yaml"), []byte("stack: [go]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	c := &dispatch.Conductor{Git: &trustedgit.Git{Dir: t.TempDir()}, Remote: func(string) string { return origin }, Train: &train.Train{}}
	w := &deployWire{url: "http://deployer:8083", c: c, tenant: config.Tenant{Name: "example-solo"}}
	if run, ok, err := w.runner(t.Context(), "example/app"); err != nil || ok || run != nil {
		t.Errorf("preview: runner = %v, %v, %v; want off without an error", run, ok, err)
	}
	if st, err := w.stages(t.Context(), "example/app"); err != nil || len(st) != 0 {
		t.Errorf("release: stages = %+v, %v; want none without an error", st, err)
	}
}

// E3: a project with targets per environment gets one stage per tenant environment, in the
// tenant's order, each with its own recipe; the legacy release keeps the single target.
func TestStagesFollowTheTenantsEnvironments(t *testing.T) {
	t.Parallel()
	origin := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "init.defaultBranch=main"}, args...)...) //nolint:gosec // a test helper
		cmd.Dir = origin
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(doc string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(origin, ".nightshift"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(origin, ".nightshift", "project.yaml"), []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-q", "-m", "project")
	}
	git("init", "-q")
	write("capabilities: { merge_train: true }\nenvironments:\n  prod: { release: { kind: compose-local, file: deploy/prod.yaml } }\n  local: { release: { kind: compose-local, file: deploy/local.yaml } }\n")
	tenant := config.Tenant{Name: "example-team", Environments: []config.Environment{{Name: "local", Promote: config.PromoteAuto}, {Name: "prod", Promote: config.PromoteButton, Production: true}}}
	c := &dispatch.Conductor{Git: &trustedgit.Git{Dir: t.TempDir()}, Remote: func(string) string { return origin }, Train: &train.Train{}}
	w := &deployWire{url: "http://deployer:8083", c: c, tenant: tenant}
	st, err := w.stages(t.Context(), "example/app")
	if err != nil || len(st) != 2 {
		t.Fatalf("stages = %+v, %v", st, err)
	}
	for i, want := range []struct {
		env, file string
		auto      bool
	}{{"local", "deploy/local.yaml", true}, {"prod", "deploy/prod.yaml", false}} {
		cl, _ := st[i].Runner.Deployer.(*remote.Client)
		if st[i].Env != want.env || st[i].Auto != want.auto || cl == nil || cl.Spec.File != want.file {
			t.Errorf("stage %d = %+v (client %+v), want %s from %s", i, st[i], cl, want.env, want.file)
		}
	}
	// Review of #638: a later environment the factory cannot deploy stops the way, it does not
	// fail the release of the ones before.
	write("capabilities: { merge_train: true }\nenvironments:\n  prod: { release: ./deploy-prod.sh }\n  local: { release: { kind: compose-local, file: deploy/local.yaml } }\n")
	st, err = w.stages(t.Context(), "example/app")
	if err != nil || len(st) != 2 || st[0].Runner == nil || st[1].Runner != nil {
		t.Fatalf("stages with a script prod = %+v, %v; want local deployable, prod without a runner", st, err)
	}
	write("capabilities: { merge_train: true, release: { kind: compose-local, file: deploy/compose.yaml } }\n")
	st, err = w.stages(t.Context(), "example/app")
	if err != nil || len(st) != 2 || st[0].Env != "" || st[0].Name != "local" || st[0].Runner == nil || st[1].Runner != nil {
		t.Fatalf("legacy stages = %+v, %v; want the release on local as the single target, prod without a target", st, err)
	}
}
