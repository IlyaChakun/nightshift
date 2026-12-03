package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/customization/config"
)

func TestGitHubAccess(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		files   map[string]string
		on      bool
		wantErr bool
	}{
		"nothing":            {},
		"empty files":        {files: map[string]string{"github_token": "", "github_app_id": "", "github_app_key": ""}},
		"token":              {files: map[string]string{"github_token": "test-only"}, on: true},
		"half an app":        {files: map[string]string{"github_app_id": "12345", "github_token": "test-only"}, wantErr: true},
		"app with a bad key": {files: map[string]string{"github_app_id": "12345", "github_app_key": "not pem"}, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for file, value := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(value), 0o400); err != nil {
					t.Fatal(err)
				}
			}
			got, err := githubAccess(config.Secrets{Dir: dir}, config.CodeHost{})
			if (err != nil) != tc.wantErr || (got != nil) != tc.on {
				t.Errorf("access %v, error %v", got, err)
			}
		})
	}
}

// TestATenantTokenReachesOnlyItsRepositories: a tenant with its own token uses it for its
// repositories, whatever the host or case; the other tenant falls back to the instance's
// token (design section 17, "Secrets"; T1).
func TestATenantTokenReachesOnlyItsRepositories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(path, value string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte(value), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	tenants := map[string]config.Tenant{
		"example-solo": {Name: "example-solo", Repos: []string{"github.com/example-owner/example-solo"}},
		"example-team": {Name: "example-team", Repos: []string{"github.com/example-org/example-team"}},
	}
	write("tenants/example-solo/github_token", "solo-test-only")
	only, err := githubAccessFor(config.Secrets{Dir: dir}, tenants, config.CodeHost{})
	if err != nil || only == nil {
		t.Fatalf("access %v, error %v", only, err)
	}
	if auth, err := only.git(t.Context(), "Example-Owner/example-solo"); err != nil || auth.Token != "solo-test-only" {
		t.Fatalf("solo's repository: %+v %v", auth, err)
	}
	if _, err := only.git(t.Context(), "example-org/example-team"); err == nil {
		t.Fatal("a repository without a token got one")
	}

	write("github_token", "instance-test-only")
	both, err := githubAccessFor(config.Secrets{Dir: dir}, tenants, config.CodeHost{})
	if err != nil {
		t.Fatal(err)
	}
	if auth, err := both.git(t.Context(), "example-org/example-team"); err != nil || auth.Token != "instance-test-only" {
		t.Fatalf("team's repository: %+v %v", auth, err)
	}
	if token, err := both.forge.TokenFor(t.Context(), "example-owner/example-solo"); err != nil || token != "solo-test-only" {
		t.Fatalf("the API client used %q %v for solo's repository", token, err)
	}
}

// TestATenantWithoutACredentialIsOffAlone: with no instance credential, a tenant without its
// own token is off and the conductor runs only the tenant that has one (review of PR #260;
// T1 regression).
func TestATenantWithoutACredentialIsOffAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeSecret(t, dir, "tenants/example-solo/github_token", "solo-test-only", 0o400)
	acc, err := githubAccessFor(config.Secrets{Dir: dir}, exampleTenants, config.CodeHost{})
	if err != nil || acc == nil {
		t.Fatalf("access %v, error %v", acc, err)
	}
	if !errors.Is(acc.off["example-team"], errNoCredential) {
		t.Fatalf("team is not off: %v", acc.off)
	}
	if on := acc.on(exampleTenants); len(on) != 1 || on["example-solo"].Name == "" {
		t.Fatalf("the conductor would run %v", slices.Collect(maps.Keys(on)))
	}

	none, err := githubAccessFor(config.Secrets{Dir: t.TempDir()}, exampleTenants, config.CodeHost{})
	if err != nil || none != nil {
		t.Fatalf("no credential at all: access %v, error %v", none, err)
	}
}

// TestABadTenantTokenStopsOnlyThatTenant: a token file nightshift cannot use turns off its
// tenant, never the service, and never falls back to the instance's credential (review of
// PR #260; T1 regression).
func TestABadTenantTokenStopsOnlyThatTenant(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeSecret(t, dir, "github_token", "instance-test-only", 0o400)
	writeSecret(t, dir, "tenants/example-team/github_token", "team-test-only", 0o644)
	acc, err := githubAccessFor(config.Secrets{Dir: dir}, exampleTenants, config.CodeHost{})
	if err != nil || acc == nil {
		t.Fatalf("access %v, error %v", acc, err)
	}
	if acc.off["example-team"] == nil || len(acc.off) != 1 {
		t.Fatalf("off %v", acc.off)
	}
	if _, err := acc.git(t.Context(), "example-org/example-team"); err == nil {
		t.Fatal("a tenant with a bad token file got the instance's token")
	}
	if auth, err := acc.git(t.Context(), "example-owner/example-solo"); err != nil || auth.Token != "instance-test-only" {
		t.Fatalf("solo's repository: %+v %v", auth, err)
	}
}

// TestATenantTokenBesideAnApp: an App instance with a tenant token uses the tenant's token for
// its repositories (T1).
func TestATenantTokenBesideAnApp(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	dir := t.TempDir()
	writeSecret(t, dir, "github_app_id", "12345", 0o400)
	writeSecret(t, dir, "github_app_key", string(pemKey), 0o400)
	writeSecret(t, dir, "tenants/example-solo/github_token", "solo-test-only", 0o400)
	acc, err := githubAccessFor(config.Secrets{Dir: dir}, exampleTenants, config.CodeHost{})
	if err != nil || acc == nil {
		t.Fatalf("access %v, error %v", acc, err)
	}
	if len(acc.off) != 0 || !strings.HasPrefix(acc.kind, "GitHub App") {
		t.Fatalf("off %v, kind %q", acc.off, acc.kind)
	}
	if token, err := acc.forge.TokenFor(t.Context(), "example-owner/example-solo"); err != nil || token != "solo-test-only" {
		t.Fatalf("solo's repository: %q %v", token, err)
	}
}

var exampleTenants = map[string]config.Tenant{
	"example-solo": {Name: "example-solo", Repos: []string{"github.com/example-owner/example-solo"}},
	"example-team": {Name: "example-team", Repos: []string{"github.com/example-org/example-team"}},
}

func writeSecret(t *testing.T, dir, path, value string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, path), []byte(value), mode); err != nil {
		t.Fatal(err)
	}
}

// TestTheDoctorFailsWhenNoTenantCanSignIn: with no instance credential and only an unreadable
// tenant token, the doctor's code host check fails instead of passing (re-review of PR #260;
// T1 regression).
func TestTheDoctorFailsWhenNoTenantCanSignIn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeSecret(t, dir, "tenants/example-team/github_token", "team-test-only", 0o644)
	acc, err := githubAccessFor(config.Secrets{Dir: dir}, exampleTenants, config.CodeHost{})
	if err != nil || acc == nil || len(acc.off) != 2 {
		t.Fatalf("access %v, error %v", acc, err)
	}
	if got, err := codeHostCredential(acc, nil, exampleTenants); err == nil {
		t.Fatalf("the check passed with %q", got)
	}
	writeSecret(t, dir, "tenants/example-solo/github_token", "solo-test-only", 0o400)
	acc, err = githubAccessFor(config.Secrets{Dir: dir}, exampleTenants, config.CodeHost{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := codeHostCredential(acc, nil, exampleTenants); err != nil {
		t.Fatalf("one tenant can sign in, yet the check failed: %v", err)
	}
}

// A tenant's pull requests go to the code host the instance names, not to github.com: the REST
// client and the remote both follow code_host.
func TestAccessFollowsTheInstancesCodeHost(t *testing.T) {
	twin := fake.New(t, "tok")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, secretGitHubToken), []byte("tok"), 0o600); err != nil {
		t.Fatal(err)
	}
	host := config.CodeHost{APIURL: twin.URL, GitURL: twin.URL}
	acc, err := githubAccessFor(config.Secrets{Dir: dir}, exampleTenants, host)
	if err != nil || acc == nil {
		t.Fatalf("access: %v, %v", acc, err)
	}
	ref, err := acc.forge.OpenPR(t.Context(), codehost.OpenPR{Repo: "example/app", Head: "ns/t1", Base: "main", Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if pr, ok := twin.PR("example/app", ref.Number); !ok || pr.Head != "ns/t1" {
		t.Fatalf("the twin saw %+v, %v", pr, ok)
	}
	if got := host.Remote("example/app"); got != twin.URL+"/example/app.git" {
		t.Fatalf("remote %q", got)
	}
}

// `tenant init` follows the instance's forge by default, so its token never goes to github.com
// when the instance names another one; with no instance.yaml it is github.com.
func TestCodeHostInFollowsTheInstance(t *testing.T) {
	t.Parallel()
	if got, err := codeHostIn(t.TempDir()); err != nil || got != (config.CodeHost{}) {
		t.Fatalf("no instance.yaml: %+v, %v", got, err)
	}
	dir := instanceDir(t)
	raw, err := os.ReadFile(filepath.Join(dir, "instance.yaml")) //nolint:gosec // a path under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "instance.yaml"), append(raw, "code_host:\n  api_url: https://forge.example.com/api/v3\n  git_url: https://forge.example.com\n"...), 0o600); err != nil { //nolint:gosec // a path under t.TempDir()
		t.Fatal(err)
	}
	got, err := codeHostIn(dir)
	if err != nil || got.Remote("o/r") != "https://forge.example.com/o/r.git" {
		t.Fatalf("instance with a forge: %+v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "instance.yaml"), []byte("name: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := codeHostIn(dir); err == nil {
		t.Fatal("a broken instance.yaml fell back to github.com")
	}
}
