package runner

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ilyachakun/nightshift/internal/assurance/check"
)

func writeFiles(t *testing.T, dir string, files ...string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func names(tools []check.Tool) []string {
	var out []string
	for _, t := range tools {
		out = append(out, t.Name+"@"+t.Dir)
	}
	return out
}

// Regression (onboarding of a new tenant, 2026-11-29): a project that listed `ts` before it had
// any TypeScript ran tsc on a docs change, which could only fail.
func TestStackToolsRunOnlyWhenTheStackIsInTheCheckout(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, "go.mod")
	tools := []stackTool{
		{Name: "vet", stack: "go", detect: []string{"go.mod"}},
		{Name: "tsc", stack: "ts", detect: []string{"tsconfig.json"}},
		{Name: "eslint", stack: "ts", detect: []string{"tsconfig.json"}},
		{Name: "own", stack: "lang"},
		{Name: "pyright", stack: "python", detect: []string{"pyproject.toml"}, baseDirs: []string{"."}}, // the patch deleted it
	}
	keep, absent, unchecked := present(dir, tools, []string{"main.go"})
	if got, want := names(keep), []string{"vet@", "own@", "pyright@"}; !slices.Equal(got, want) {
		t.Fatalf("keep = %v, want %v: vet, the pack without detect files, and a stack whose file the patch deleted", got, want)
	}
	if !slices.Equal(absent, []string{"ts"}) || len(unchecked) != 0 {
		t.Fatalf("absent = %v, unchecked = %v, want [ts] and none", absent, unchecked)
	}
}

// Regression (a tenant's layout, 2026-12-02): go.mod in api/ and tsconfig.json in web/,
// nothing at the root. Detection looked at the root only, so no stack tool ran and a pull
// request that did not compile passed the gates.
func TestStackToolsRunInEachDirectoryThatHoldsTheStack(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, "api/go.mod", "web/package.json", "web/tsconfig.json", "tools/package.json",
		"web/node_modules/dep/tsconfig.json", ".hidden/go.mod", "testdata/go.mod", "docs/README.md", "README.md")
	ts := []string{"tsconfig.json"}
	tools := []stackTool{
		{Name: "go-vet", stack: "go", detect: []string{"go.mod"}},
		{Name: "tsc", stack: "ts", detect: ts},
		{Name: "eslint", stack: "js", detect: []string{"package.json"}, unless: ts},
	}
	keep, absent, _ := present(dir, tools, nil)
	want := []string{"go-vet-api@api", "tsc-web@web", "eslint-tools@tools"}
	if got := names(keep); !slices.Equal(got, want) {
		t.Fatalf("keep = %v, want %v: each stack in its own directory, never in a hidden or dependency one, and js not where ts is", got, want)
	}
	if len(absent) != 0 {
		t.Fatalf("absent = %v, want none", absent)
	}
}

// A stack whose code the patch changed but whose tools the worker lacks is named, so the gate
// knows nothing compiled it. A change to its documents alone, or to another directory, is not.
func TestAStackWithoutARunnableToolIsUnchecked(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, "api/go.mod")
	tools := []stackTool{
		{Name: "go-vet", stack: "go", detect: []string{"go.mod"}, missing: true},
		{Name: "tsc", stack: "ts", detect: []string{"tsconfig.json"}, missing: true},
		{Name: "pyright", stack: "python", detect: []string{"pyproject.toml"}, missing: true},
		{Name: "ruff", stack: "python", detect: []string{"pyproject.toml"}, baseDirs: []string{"."}},
	}
	keep, absent, unchecked := present(dir, tools, []string{"api/main.go", "web/x.ts"})
	if got := names(keep); !slices.Equal(got, []string{"ruff@"}) {
		t.Fatalf("keep = %v, want ruff only", got)
	}
	if !slices.Equal(unchecked, []string{"go"}) || !slices.Equal(absent, []string{"ts"}) {
		t.Fatalf("unchecked = %v, absent = %v, want [go] (a missing tool, code changed) and [ts] (no code)", unchecked, absent)
	}
	for _, changed := range [][]string{nil, {"api/README.md"}, {"apiary/x.go", "docs/a.md"}} {
		if _, _, unchecked := present(dir, tools, changed); len(unchecked) != 0 {
			t.Errorf("changed %v: unchecked = %v, want none", changed, unchecked)
		}
	}
}

func TestTwoDirectoriesWithOneSlugGetTwoNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, "web.app/tsconfig.json", "web-app/tsconfig.json")
	keep, _, _ := present(dir, []stackTool{{Name: "tsc", stack: "ts", detect: []string{"tsconfig.json"}}}, nil)
	if got := names(keep); !slices.Equal(got, []string{"tsc-web-app@web-app", "tsc-web-app-2@web.app"}) {
		t.Fatalf("keep = %v, want two names", got)
	}
}

func TestChangedPathsReadsAPatch(t *testing.T) {
	t.Parallel()
	patch := "diff --git a/api/x.go b/api/x.go\n--- a/api/x.go\n+++ b/api/x.go\n@@ -1 +1 @@\n-a\n+b\n" +
		"diff --git a/old.go b/old.go\ndeleted file mode 100644\n--- a/old.go\n+++ /dev/null\n" +
		"diff --git a/web/new.ts b/web/new.ts\nnew file mode 100644\n--- /dev/null\n+++ b/web/new.ts\n@@ -0,0 +1 @@\n+--- a/not/a/header\n"
	got := changedPaths([]byte(patch))
	if want := []string{"api/x.go", "old.go", "web/new.ts"}; !slices.Equal(got, want) {
		t.Fatalf("changedPaths = %v, want %v", got, want)
	}
}

func TestInDirNamesTheToolAfterItsDirectory(t *testing.T) {
	t.Parallel()
	for dir, want := range map[string]string{".": "tsc", "web": "tsc-web", "Web.App": "tsc-web-app", "--": "tsc-dir"} {
		if got := inDir(check.Tool{Name: "tsc"}, dir).Name; got != want {
			t.Errorf("inDir(%q) = %q, want %q", dir, got, want)
		}
	}
}
