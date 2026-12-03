package fake_test

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
)

func TestGitRoutesNeedBasicTokenAndAKnownRepository(t *testing.T) {
	s := fake.New(t, "tok")
	s.GitRoot = t.TempDir()
	if err := s.Seed("example/app", "trunk", ""); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path, user, pass string
		want                   int
	}{
		{"no credentials", "/example/app.git/info/refs?service=git-upload-pack", "", "", http.StatusUnauthorized},
		{"wrong token", "/example/app.git/info/refs?service=git-upload-pack", "x-access-token", "bad", http.StatusUnauthorized},
		{"known", "/example/app.git/info/refs?service=git-upload-pack", "x-access-token", "tok", http.StatusOK},
		{"unknown repository", "/example/other.git/info/refs?service=git-upload-pack", "x-access-token", "tok", http.StatusNotFound},
		{"path escape", "/example/..%2f..%2fetc.git/info/refs?service=git-upload-pack", "x-access-token", "tok", http.StatusUnauthorized},
		{"unknown service", "/example/app.git/info/refs?service=git-evil", "x-access-token", "tok", http.StatusNotFound},
	} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, s.URL+tc.path, http.NoBody)
		if tc.user != "" {
			req.SetBasicAuth(tc.user, tc.pass)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
	// The repository document names the seeded branch.
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, s.URL+"/repos/example/app", http.NoBody)
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("repo doc: %d", resp.StatusCode)
	}
}

// A restart of the twin on the same root seeds again and must keep the history.
func TestSeedKeepsAnExistingBranch(t *testing.T) {
	root := t.TempDir()
	first := fake.NewServer("tok")
	first.GitRoot = root
	if err := first.Seed("example/app", "main", ""); err != nil {
		t.Fatal(err)
	}
	req := func() string {
		out, err := exec.CommandContext(t.Context(), "git", "-C", root+"/example/app.git", "rev-parse", "main").Output() //nolint:gosec // G204: fixed arguments in a test
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	run := func(args ...string) string {
		out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", root + "/example/app.git", "-c", "user.name=t", "-c", "user.email=t@example.test"}, args...)...).Output() //nolint:gosec // G204: fixed arguments in a test
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	run("update-ref", "refs/heads/main", run("commit-tree", "main^{tree}", "-p", "main", "-m", "work")) // main moves on
	before := req()
	second := fake.NewServer("tok")
	second.GitRoot = root
	if err := second.Seed("example/app", "main", ""); err != nil {
		t.Fatal(err)
	}
	if after := req(); after != before {
		t.Fatalf("main moved from %s to %s on a second Seed", before, after)
	}
}

func TestSeedFromAFolder(t *testing.T) {
	from := t.TempDir()
	if err := os.MkdirAll(filepath.Join(from, ".nightshift"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(from, ".nightshift", "project.yaml"), []byte("name: app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := fake.NewServer("tok")
	s.GitRoot = t.TempDir()
	if err := s.Seed("example/app", "main", from); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), "git", "-C", s.GitRoot+"/example/app.git", "show", "main:.nightshift/project.yaml").Output() //nolint:gosec // G204: fixed arguments in a test
	if err != nil || string(out) != "name: app\n" {
		t.Fatalf("the seeded file: %q, %v", out, err)
	}
}
