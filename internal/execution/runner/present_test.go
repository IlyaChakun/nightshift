package runner

import (
	"os"
	"path/filepath"
	"testing"
)

// Regression (onboarding of a new tenant, 2026-11-29): a project that listed `ts` before it had
// any TypeScript ran tsc on a docs change, which could only fail.
func TestStackToolsRunOnlyWhenTheStackIsInTheCheckout(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tools := []stackTool{
		{Name: "vet", stack: "go", detect: []string{"go.mod"}},
		{Name: "tsc", stack: "ts", detect: []string{"tsconfig.json"}},
		{Name: "eslint", stack: "ts", detect: []string{"tsconfig.json"}},
		{Name: "own", stack: "lang"},
	}
	keep, absent := present(dir, tools)
	if len(keep) != 2 || keep[0].Name != "vet" || keep[1].Name != "own" {
		t.Fatalf("keep = %+v, want vet and the pack without detect files", keep)
	}
	if len(absent) != 1 || absent[0] != "ts" {
		t.Fatalf("absent = %v, want [ts]", absent)
	}
}
