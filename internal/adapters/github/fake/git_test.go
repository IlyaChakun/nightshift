package fake_test

import (
	"net/http"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
)

func TestGitRoutesNeedBasicTokenAndAKnownRepository(t *testing.T) {
	s := fake.New(t, "tok")
	s.GitRoot = t.TempDir()
	if err := s.Seed("example/app", "trunk"); err != nil {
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
