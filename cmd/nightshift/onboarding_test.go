package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/github"
	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/customization/onboard"
)

// TestOnboardANewTenantEndToEnd is the onboarding of a new project as a repeatable check, with
// no model, network or token: discovery on a repository with only a README, the interview's
// answers as drafts, initialization, the pull request on the GitHub twin, and the doctor on
// the pushed branch (regression: onboarding of a new tenant, 2026-11-29;
// docs/live-checks/onboarding-new-tenant.md is the same flow on a real stack).
func TestOnboardANewTenantEndToEnd(t *testing.T) {
	const name = "example-solo"
	up, work, cfg := t.TempDir(), t.TempDir(), t.TempDir()
	gitIn(t, up, "init", "-q", "-b", "main")
	writeTestFile(t, filepath.Join(up, "README.md"), "# example\n")
	gitIn(t, up, "add", ".")
	gitIn(t, up, "commit", "-q", "-m", "init")
	onboarding := filepath.Join(work, "onboarding")

	// Step 4: discovery writes drafts that are not valid yet.
	var stdout, stderr bytes.Buffer
	if code := run([]string{"tenant", "init", name, "--discover", "--repo-dir", up, "--onboarding", onboarding, "--stacks", "../../stacks"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("discover: exit %d: %s", code, stderr.String())
	}
	gaps, err := os.ReadFile(filepath.Join(onboarding, "gaps.md")) //nolint:gosec // a path in the test temp dir
	if err != nil || !strings.Contains(string(gaps), "Stack: no go.mod") {
		t.Fatalf("gaps.md: %v %s", err, gaps)
	}
	initArgs := []string{"tenant", "init", name, "--repo-dir", up, "--onboarding", onboarding, "--out", filepath.Join(work, "pr"),
		"--tenant-file", filepath.Join(cfg, "tenants", name, "tenant.yaml"), "--stacks", "../../stacks"}
	if code := run(initArgs, &stdout, &stderr); code != exitFailure || !strings.Contains(stderr.String(), "project.yaml") {
		t.Fatalf("init on the discovery drafts: exit %d: %s", code, stderr.String())
	}

	// Step 5: the onboard-tenant interview's answers for an empty repository.
	tenant, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tenants", name, "tenant.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(onboarding, "tenant.yaml"), string(tenant))
	writeTestFile(t, filepath.Join(onboarding, "project.yaml"), "name: "+name+"\nstack: [go]\ninstructions: [AGENTS.md, docs/how-we-work.md]\nverify: go test ./...\ncapabilities: { merge_train: true }\nblast_radius: .nightshift/blast-radius.yaml\n")
	hww, err := os.ReadFile(filepath.Join("..", "..", "templates", "how-we-work.md"))
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(onboarding, "how-we-work.md"), strings.ReplaceAll(string(hww), "(ask)", "(answered)"))
	writeTestFile(t, filepath.Join(onboarding, "blast-radius.yaml"), "levels:\n  critical:\n    paths: [\".github/**\", \".nightshift/**\"]\n  low:\n    paths: [\"**/*.md\"]\n")

	// Step 6: initialization validates, puts tenant.yaml in place and writes the files.
	stderr.Reset()
	if code := run(initArgs, &stdout, &stderr); code != exitOK {
		t.Fatalf("init: exit %d: %s", code, stderr.String())
	}
	for _, f := range []string{"pr/.nightshift/project.yaml", "pr/.nightshift/blast-radius.yaml", "pr/AGENTS.md", "pr/LEARNINGS.md", "pr/" + onboard.HowWeWork, "pr/.github/workflows/verify.yml"} {
		if _, err := os.Stat(filepath.Join(work, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	res, problems := onboard.Initialize(os.DirFS(up), os.DirFS(onboarding), config.NewValidator(), []string{"go"}, name)
	if onboard.HasErrors(problems) {
		t.Fatal(problems)
	}
	twin := fake.New(t, "tok")
	ref, err := openOnboardingPR(t.Context(), onboardPR{
		Repo: "example-owner/example-solo", Base: "main", Remote: up, Token: "tok",
		Files: res.Files, Body: onboard.PRBody(res), Forge: &github.Client{BaseURL: twin.URL, Token: "tok"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if pr, ok := twin.PR("example-owner/example-solo", ref.Number); !ok || !pr.Draft {
		t.Fatalf("pull request: %+v", pr)
	}

	doctorOnBranch(t, up, cfg, name, res.Manual[".github/workflows/verify.yml"])
}

// doctorOnBranch is step 7: the doctor on the pushed branch fails without CI and passes once a
// person adds the workflow.
func doctorOnBranch(t *testing.T, up, cfg, name string, workflow []byte) {
	t.Helper()
	secrets := t.TempDir()
	var stdout, stderr bytes.Buffer
	checkout := t.TempDir()
	gitIn(t, checkout, "clone", "-q", "-b", "ns/onboard", up, ".")
	for _, f := range []string{"instance.yaml", "providers.yaml"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "instances", "personal", f)) //nolint:gosec // fixtures of this repository
		if err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(cfg, f), string(raw))
	}
	for _, s := range []string{"github_token", "chat_bot_token", "chat_app_token"} {
		writeTestFile(t, filepath.Join(secrets, s), "x")
	}
	doctor := []string{"tenant", "doctor", name, "--config", cfg, "--secrets", secrets, "--repo-dir", checkout, "--stacks", "../../stacks"}
	stdout.Reset()
	if code := run(doctor, &stdout, &stderr); code != exitFailure || !strings.Contains(stdout.String(), "FAIL  CI") {
		t.Fatalf("doctor without CI: exit %d:\n%s", code, stdout.String())
	}
	writeTestFile(t, filepath.Join(checkout, ".github", "workflows", "verify.yml"), string(workflow))
	stdout.Reset()
	if code := run(doctor, &stdout, &stderr); code != exitOK {
		t.Fatalf("doctor: exit %d:\n%s%s", code, stdout.String(), stderr.String())
	}
}

func TestOnboardingPRNamesAnEmptyRepository(t *testing.T) {
	up := t.TempDir()
	gitIn(t, up, "init", "-q", "-b", "main")
	twin := fake.New(t, "tok")
	_, err := openOnboardingPR(t.Context(), onboardPR{
		Repo: "example-owner/example-solo", Base: "main", Remote: up, Token: "tok",
		Files: map[string][]byte{"a.md": []byte("x\n")}, Forge: &github.Client{BaseURL: twin.URL, Token: "tok"},
	})
	if err == nil || !strings.Contains(err.Error(), "empty repository") {
		t.Fatalf("err = %v", err)
	}
}

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil { //nolint:gosec // a path in the test temp dir
		t.Fatal(err)
	}
}
