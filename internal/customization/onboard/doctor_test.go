package onboard_test

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/customization/onboard"
	"github.com/ilyachakun/nightshift/internal/customization/stack"
)

const validProject = `name: demo
stack: [go]
verify: make verify
capabilities: { merge_train: true }
blast_radius: .nightshift/blast-radius.yaml
`

const blastRules = "levels:\n  low:\n    paths: [\"**/*.md\"]\n"

func byName(rs []onboard.Result, name string) (onboard.Result, bool) {
	for _, r := range rs {
		if r.Name == name {
			return r, true
		}
	}
	return onboard.Result{}, false
}

func doctor(repo fstest.MapFS, missingTool string, missingSecret string, chat string) onboard.Doctor {
	var t config.Tenant
	t.Chat.Adapter = chat
	return onboard.Doctor{
		Tenant: t, Repo: repo, Validator: config.NewValidator(),
		Look: func(n string) error {
			if n == missingTool {
				return errors.New("not found")
			}
			return nil
		},
		Secret: func(n string) error {
			if n == missingSecret {
				return errors.New("missing")
			}
			return nil
		},
	}
}

func TestDoctorPassesAConnectedProject(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		".nightshift/project.yaml": file(validProject + "instructions: [AGENTS.md, docs/how-we-work.md]\n"), ".nightshift/blast-radius.yaml": file(blastRules), "AGENTS.md": file("x"), ".golangci.yml": file("x"),
		"mise.toml": file("x"), "mise.lock": file("x"), ".github/workflows/ci.yml": file("x"), "SECURITY.md": file("x"), onboard.HowWeWork: file("x"),
	}
	rs := doctor(repo, "", "", "chat-app").Run()
	if onboard.Failed(rs) {
		t.Fatalf("a connected project failed:\n%s", onboard.Format(rs))
	}
	for _, r := range rs {
		if r.Status == onboard.Warn {
			t.Errorf("unexpected warning: %+v", r)
		}
	}
}

func TestDoctorFailsOnWhatBlocksAndWarnsOnWhatIsMissing(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{".nightshift/project.yaml": file(validProject), ".nightshift/blast-radius.yaml": file(blastRules)}
	rs := doctor(repo, "go", "chat_app_token", "chat-app").Run()
	for _, name := range []string{"tool go", "secret chat_app_token"} {
		if r, ok := byName(rs, name); !ok || r.Status != onboard.Fail {
			t.Errorf("%s: %+v %v", name, r, ok)
		}
	}
	for _, name := range []string{"ready: project instructions", "ready: how we work"} {
		if r, _ := byName(rs, name); r.Status != onboard.Warn || r.Fix == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if !strings.Contains(onboard.Format(rs), "fix: ") {
		t.Error("the report names no fixes")
	}
	// github-only chat needs no chat tokens.
	rs = doctor(repo, "", "chat_bot_token", "github-only").Run()
	if _, ok := byName(rs, "secret chat_bot_token"); ok {
		t.Error("a github-only tenant was asked for a chat token")
	}
	// The inbox lives in the book.
	rs = doctor(repo, "", "chat_bot_token", "inbox").Run()
	if _, ok := byName(rs, "secret chat_bot_token"); ok {
		t.Error("an inbox tenant was asked for a chat token")
	}
}

func TestDoctorFailsWithoutAValidProjectFile(t *testing.T) {
	t.Parallel()
	for name, repo := range map[string]fstest.MapFS{
		"missing": {},
		"invalid": {".nightshift/project.yaml": file("name: Bad Name\n")},
	} {
		rs := doctor(repo, "", "", "").Run()
		if r, _ := byName(rs, "project.yaml"); r.Status != onboard.Fail {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestDoctorAcceptsAPinnedToolchainAndWarnsOnAStackWithoutAPack(t *testing.T) {
	t.Parallel()
	project := "name: demo\nstack: [rust]\nverify: make verify\ncapabilities: { merge_train: true }\nblast_radius: x\n"
	repo := fstest.MapFS{".nightshift/project.yaml": file(project), "x": file(blastRules), "mise.toml": file("[tools]\nrust = \"1.90\"\n")}
	d := doctor(repo, "cargo", "", "chat-app") // the worker has no cargo, and needs none: mise installs it
	d.Packs = stack.Packs{"go": {Name: "go"}}
	rs := d.Run()
	if r, _ := byName(rs, "toolchain"); r.Status != onboard.OK || !strings.Contains(r.Detail, "mise.toml") {
		t.Fatalf("toolchain: %+v\n%s", r, onboard.Format(rs))
	}
	if r, ok := byName(rs, "toolchain lock"); !ok || r.Status != onboard.Warn || !strings.Contains(r.Fix, "mise lock") {
		t.Fatalf("toolchain lock: %+v", r)
	}
	locked := fstest.MapFS{".nightshift/project.yaml": repo[".nightshift/project.yaml"], "x": repo["x"], "mise.toml": repo["mise.toml"], "mise.lock": file("[tools]\n")}
	lockedRun := doctor(locked, "cargo", "", "chat-app").Run()
	if r, _ := byName(lockedRun, "toolchain"); r.Status != onboard.OK {
		t.Fatalf("toolchain with a lock: %+v", r)
	}
	if _, ok := byName(lockedRun, "toolchain lock"); ok {
		t.Fatal("a committed mise.lock was still reported")
	}
	dotLock := fstest.MapFS{".nightshift/project.yaml": repo[".nightshift/project.yaml"], "x": repo["x"], "mise.toml": repo["mise.toml"], ".mise.lock": file("[tools]\n")}
	if _, ok := byName(doctor(dotLock, "cargo", "", "chat-app").Run(), "toolchain lock"); !ok {
		t.Fatal("a .mise.lock, which mise never reads, silenced the warning")
	}
	if r, ok := byName(rs, "stack rust"); !ok || r.Status != onboard.Warn || !strings.Contains(r.Fix, ".nightshift/stacks/rust") {
		t.Fatalf("stack rust: %+v", r)
	}
	if _, ok := byName(rs, "tool cargo"); ok {
		t.Fatal("a pinned project was asked for a toolchain binary")
	}

	// Without mise on the worker, a pinned project fails; without a pin, a missing toolchain names mise.toml as the fix.
	if rs := doctor(repo, "mise", "", "chat-app").Run(); !onboard.Failed(rs) {
		t.Fatalf("a pinned toolchain without mise passed:\n%s", onboard.Format(rs))
	}
	bare := fstest.MapFS{".nightshift/project.yaml": file(validProject), ".nightshift/blast-radius.yaml": file(blastRules)}
	rs = doctor(bare, "go", "", "chat-app").Run()
	if r, _ := byName(rs, "tool go"); r.Status != onboard.Fail || !strings.Contains(r.Fix, "mise.toml") {
		t.Fatalf("tool go: %+v", r)
	}
}

func TestDoctorCountsAProjectPackAndRefusesABrokenOne(t *testing.T) {
	t.Parallel()
	packs := stack.Packs{"go": {Name: "go"}}
	repo := fstest.MapFS{
		".nightshift/project.yaml":          file("name: demo\nstack: [lang]\nverify: make verify\ncapabilities: { merge_train: true }\nblast_radius: .nightshift/blast-radius.yaml\n"),
		".nightshift/stacks/lang/pack.yaml": file("name: lang\ndetect: [lang.cfg]\ntoolchain: [make]\ntools: []\n"),
		".nightshift/blast-radius.yaml":     file(blastRules),
		".github/workflows/ci.yml":          file("x"),
		"lang.cfg":                          file("x"),
		"mise.toml":                         file("x"),
	}
	d := doctor(repo, "", "", "inbox")
	d.Packs = packs
	rs := d.Run()
	if _, warned := byName(rs, "stack lang"); warned || onboard.Failed(rs) {
		t.Fatalf("a stack with a project pack needs no warning:\n%s", onboard.Format(rs))
	}
	repo[".nightshift/stacks/lang/pack.yaml"] = file("name: other\n")
	d = doctor(repo, "", "", "inbox")
	d.Packs = packs
	if rs := d.Run(); !onboard.Failed(rs) {
		t.Fatalf("a broken project pack must fail the doctor:\n%s", onboard.Format(rs))
	}
}

func TestDoctorWarnsWhenAProjectPackReplacesAFactoryPack(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		".nightshift/project.yaml":        file("name: demo\nstack: [go]\nverify: make verify\ncapabilities: { merge_train: true }\nblast_radius: .nightshift/blast-radius.yaml\n"),
		".nightshift/stacks/go/pack.yaml": file("name: go\ndetect: [go.mod]\ntoolchain: [make]\ntools: []\n"),
		"mise.toml":                       file("x"),
	}
	d := doctor(repo, "", "", "inbox")
	d.Packs = stack.Packs{"go": {Name: "go"}}
	if r, ok := byName(d.Run(), "stack pack go"); !ok || r.Status != onboard.Warn {
		t.Fatalf("a replaced factory pack must be a warning: %+v", r)
	}
}

// Regression (onboarding of a new tenant, 2026-11-29): a project file whose blast radius file
// is missing passed the doctor, and so did a repository without CI, where every task waits in
// checks forever.
func TestDoctorFailsWithoutBlastRadiusFileOrCI(t *testing.T) {
	t.Parallel()
	base := fstest.MapFS{".nightshift/project.yaml": file(validProject), "mise.toml": file("x")}
	if r, _ := byName(doctor(base, "", "", "inbox").Run(), "project.yaml"); r.Status != onboard.Fail || !strings.Contains(r.Detail, "blast_radius") {
		t.Fatalf("missing blast radius file: %+v", r)
	}
	base[".nightshift/blast-radius.yaml"] = file(blastRules)
	if r, _ := byName(doctor(base, "", "", "inbox").Run(), "CI"); r.Status != onboard.Fail {
		t.Fatalf("no CI: %+v", r)
	}
	base[".nightshift/project.yaml"] = file(validProject + "tests: { ci: buildkite }\n")
	if r, _ := byName(doctor(base, "", "", "inbox").Run(), "CI"); r.Status != onboard.Warn {
		t.Fatalf("an external CI: %+v", r)
	}
	base[".github/workflows/ci.yml"] = file("x")
	if rs := doctor(base, "", "", "inbox").Run(); onboard.Failed(rs) {
		t.Fatalf("a complete project failed:\n%s", onboard.Format(rs))
	}
}

// Regression (onboarding of a new tenant, 2026-11-29): a stack listed before it has any files
// ran its tools on every patch and the doctor said nothing.
func TestDoctorWarnsAboutAStackWithoutItsFiles(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{".nightshift/project.yaml": file(validProject), ".nightshift/blast-radius.yaml": file(blastRules), "mise.toml": file("x")}
	d := doctor(repo, "", "", "inbox")
	d.Packs = stack.Packs{"go": {Name: "go", Detect: []string{"go.mod"}}}
	if r, ok := byName(d.Run(), "stack go"); !ok || r.Status != onboard.Warn || !strings.Contains(r.Detail, "go.mod") {
		t.Fatalf("stack go: %+v", r)
	}
	repo["go.mod"] = file("module x\n")
	if _, ok := byName(d.Run(), "stack go"); ok {
		t.Fatal("a present stack needs no warning")
	}
}

// Regression (Mac live check, 2026-12-03): a project with go.mod in api/ and tsconfig.json in
// web/ got "none of go.mod is in the repository" although the runner checks both directories.
// A stack two levels down, or only under node_modules, is still not found, as in the runner.
func TestDoctorFindsAStackInATopLevelDirectory(t *testing.T) {
	t.Parallel()
	project := strings.Replace(validProject, "stack: [go]", "stack: [go, ts]", 1)
	repo := fstest.MapFS{".nightshift/project.yaml": file(project), ".nightshift/blast-radius.yaml": file(blastRules), "mise.toml": file("x"),
		"api/go.mod": file("module x\n"), "web/tsconfig.json": file("{}"), "node_modules/go.mod": file("module y\n")}
	d := doctor(repo, "", "", "inbox")
	d.Packs = stack.Packs{"go": {Name: "go", Detect: []string{"go.mod"}}, "ts": {Name: "ts", Detect: []string{"tsconfig.json"}}}
	for _, name := range []string{"stack go", "stack ts"} {
		if r, ok := byName(d.Run(), name); ok {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// A detect_unless file in the same directory hands it to another pack, as in the runner.
	d.Packs["ts"] = stack.Pack{Name: "ts", Detect: []string{"tsconfig.json"}, DetectUnless: []string{"deno.json"}}
	repo["web/deno.json"] = file("{}")
	if r, ok := byName(d.Run(), "stack ts"); !ok || r.Status != onboard.Warn {
		t.Fatalf("a directory another pack covers: %+v", r)
	}
	delete(repo, "api/go.mod")
	repo["services/api/go.mod"] = file("module x\n")
	if r, ok := byName(d.Run(), "stack go"); !ok || r.Status != onboard.Warn {
		t.Fatalf("a stack two levels down: %+v", r)
	}
}

// Regression (a tenant repository went public, 2026-11-29): the doctor said nothing about
// files that look personal.
func TestDoctorWarnsAboutPersonalLookingFiles(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{".nightshift/project.yaml": file(validProject), ".nightshift/blast-radius.yaml": file(blastRules), "CLAUDE.local.md": file("x"), ".env": file("x")}
	if r, ok := byName(doctor(repo, "", "", "inbox").Run(), "personal files"); !ok || r.Status != onboard.Warn || !strings.Contains(r.Detail, "CLAUDE.local.md, .env") {
		t.Fatalf("personal files: %+v", r)
	}
}

// Review of #525: the runner reads only listed instruction files, so an unlisted
// docs/how-we-work.md reaches no role and the doctor says so.
func TestDoctorWarnsOnAnUnlistedHowWeWork(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{".nightshift/project.yaml": file(validProject), ".nightshift/blast-radius.yaml": file(blastRules), onboard.HowWeWork: file("x")}
	if r, _ := byName(doctor(repo, "", "", "chat-app").Run(), "ready: how we work"); r.Status != onboard.Warn || !strings.Contains(r.Fix, "instructions") {
		t.Fatalf("%+v", r)
	}
}

// Each environment's target is checked against the tenant's list, the deployer and the checkout
// (plan item E6; review of #651: a target the deployer cannot run passed).
func TestDoctorChecksEachEnvironmentTarget(t *testing.T) {
	t.Parallel()
	project := validProject + `environments:
  staging:
    release: { kind: compose-local, file: ./deploy/staging.yml }
    smoke: tools/smoke.sh
  production:
    release: { kind: compose-local, file: deploy/missing.yml }
`
	repo := fstest.MapFS{".nightshift/project.yaml": file(project), ".nightshift/blast-radius.yaml": file(blastRules), "deploy/staging.yml": file("x")}
	d := doctor(repo, "", "", "chat-app")
	d.Tenant.Name = "demo"
	d.Tenant.Environments = []config.Environment{
		{Name: "local", Promote: config.PromoteAuto}, {Name: "staging", Promote: config.PromoteAuto},
		{Name: "production", Promote: config.PromoteButton, Production: true},
	}
	rs := d.Run()
	for name, want := range map[string]onboard.Status{
		"environment local": onboard.Warn, "environment staging": onboard.OK, "environment staging commands": onboard.Warn, "environment production": onboard.Fail,
	} {
		if r, ok := byName(rs, name); !ok || r.Status != want {
			t.Errorf("%s: want %s, got %+v", name, want, r)
		}
	}
	if r, _ := byName(rs, "environment production"); !strings.Contains(r.Detail, "deploy/missing.yml") {
		t.Errorf("the missing recipe is not named: %+v", r)
	}

	d.Tenant.Environments = d.Tenant.Environments[:2]
	if r, ok := byName(d.Run(), "environments"); !ok || r.Status != onboard.Fail || !strings.Contains(r.Detail, "production") {
		t.Errorf("a target for an environment the tenant does not list passed: %+v", r)
	}

	// What the deployer cannot run fails: a project command, and compose-local without a recipe.
	for _, release := range []string{"./tools/release.sh", "{ kind: compose-local }"} {
		repo[".nightshift/project.yaml"] = file(validProject + "environments:\n  staging:\n    release: " + release + "\n")
		if r, _ := byName(d.Run(), "environment staging"); r.Status != onboard.Fail {
			t.Errorf("release %s: %+v", release, r)
		}
	}
	// compose-local without its own file takes the compose-local preview's recipe, as the deployer does.
	repo[".nightshift/project.yaml"] = file(strings.Replace(validProject, "capabilities: { merge_train: true }", "capabilities: { merge_train: true, preview: { kind: compose-local, file: deploy/staging.yml, entry: web } }", 1) +
		"environments:\n  staging:\n    release: { kind: compose-local }\n")
	if r, _ := byName(d.Run(), "environment staging"); r.Status != onboard.OK {
		t.Errorf("the preview's recipe: %+v", r)
	}
}
