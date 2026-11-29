package trustedgit_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/ilyachakun/nightshift/internal/control/trustedgit"
)

// file is one file of a tree: its bytes and whether it is executable.
type file struct {
	body string
	exec bool
}

// roundTrip commits before as the base, makes the worker's change with edit in a checkout,
// takes the worker's patch (gitops.Diff), applies it in nightshift's copy (ApplyPatch) and
// returns the tree of the resulting commit next to the worker's tree. A patch the worker
// produces must give nightshift exactly the worker's files (live task, 2026-11-29: a patch that
// lost its last context line never applied, and the task sat in building).
func roundTrip(t *testing.T, before map[string]file, edit func(dir string)) (worker, applied map[string]file) {
	t.Helper()
	up := t.TempDir()
	sh(t, up, "init", "-q", "-b", "main")
	writeTree(t, up, before)
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-q", "--allow-empty", "-m", "base")
	base := sh(t, up, "rev-parse", "HEAD")

	g := &trustedgit.Git{Dir: t.TempDir(), Guard: guard(t)}
	ctx := t.Context()
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(t.TempDir(), "work")
	if err := g.Checkout(ctx, mirror, work, base); err != nil {
		t.Fatal(err)
	}
	edit(work)
	patch, err := g.Diff(ctx, work, base)
	if err != nil {
		t.Fatal(err)
	}
	sha, err := g.ApplyPatch(ctx, mirror, "ns/1", base, patch, trustedgit.Identity{Name: "nightshift", Email: "ns@example.test"}, "feat: round trip")
	if err != nil {
		t.Fatalf("the worker's patch does not apply: %v\n%q", err, clipPatch(patch))
	}
	out := filepath.Join(t.TempDir(), "out")
	if err := g.Checkout(ctx, mirror, out, sha); err != nil {
		t.Fatal(err)
	}
	return readTree(t, work), readTree(t, out)
}

func checkRoundTrip(t *testing.T, before map[string]file, edit func(dir string)) {
	t.Helper()
	worker, applied := roundTrip(t, before, edit)
	if !maps.Equal(worker, applied) {
		for _, name := range slices.Sorted(maps.Keys(worker)) {
			if worker[name] != applied[name] {
				t.Errorf("%s: worker %q (exec %v), applied %q (exec %v)", name, clip(worker[name].body), worker[name].exec, clip(applied[name].body), applied[name].exec)
			}
		}
		for name := range applied {
			if _, ok := worker[name]; !ok {
				t.Errorf("%s: applied but not in the worker's tree", name)
			}
		}
	}
}

func TestPatchesSurviveTheRoundTrip(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("entry of the ledger, kept to test large patches\n", 5000) + "\n" // ~250 KB
	binary := string([]byte{0, 1, 2, 0xff, 0xfe, '\n', 0, 'x'})
	cases := map[string]struct {
		before map[string]file
		edit   func(t *testing.T, dir string)
	}{
		"blank last context line": {map[string]file{"doc.md": {body: "a\nb\nc\n\n"}},
			func(t *testing.T, d string) { write(t, d, "doc.md", "A\nb\nc\n\n") }},
		"trailing spaces": {map[string]file{"doc.md": {body: "a  \nb\t\nc \n"}},
			func(t *testing.T, d string) { write(t, d, "doc.md", "A  \nb\t\nc \nd  \n") }},
		"no final newline added": {map[string]file{"doc.md": {body: "a\nb"}},
			func(t *testing.T, d string) { write(t, d, "doc.md", "a\nb\n") }},
		"no final newline removed": {map[string]file{"doc.md": {body: "a\nb\n"}},
			func(t *testing.T, d string) { write(t, d, "doc.md", "a\nB") }},
		"CRLF lines": {map[string]file{"win.txt": {body: "a\r\nb\r\n\r\n"}},
			func(t *testing.T, d string) { write(t, d, "win.txt", "A\r\nb\r\n\r\n") }},
		"large new file ending in a blank line": {nil,
			func(t *testing.T, d string) { write(t, d, "docs/ledger.md", big) }},
		"large file edited before its final blank line": {map[string]file{"docs/ledger.md": {body: big}},
			func(t *testing.T, d string) {
				write(t, d, "docs/ledger.md", strings.TrimSuffix(big, "\n")+"entry abc1234\n\n")
			}},
		"binary file added and changed": {map[string]file{"img.bin": {body: binary}},
			func(t *testing.T, d string) {
				write(t, d, "img.bin", binary+"\x00more")
				write(t, d, "new.bin", binary)
			}},
		"rename with a change": {map[string]file{"old/name.txt": {body: strings.Repeat("same line\n", 20)}},
			func(t *testing.T, d string) {
				remove(t, d, "old/name.txt")
				write(t, d, "new/name.txt", strings.Repeat("same line\n", 20)+"one more\n")
			}},
		"mode change only": {map[string]file{"run.sh": {body: "#!/bin/sh\necho hi\n"}},
			func(t *testing.T, d string) { chmod(t, d, "run.sh", 0o755) }},
		"delete": {map[string]file{"gone.txt": {body: "x\n"}, "kept.txt": {body: "y\n"}},
			func(t *testing.T, d string) { remove(t, d, "gone.txt") }},
		"names with spaces and unicode": {nil,
			func(t *testing.T, d string) { write(t, d, "docs/Plan für Phase 1.md", "ü\n") }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkRoundTrip(t, tc.before, func(d string) { tc.edit(t, d) })
		})
	}
}

// TestRandomTextEditsSurviveTheRoundTrip edits files made of the lines that broke patches before:
// blank, space-only, trailing spaces, carriage returns, and no final newline.
func TestRandomTextEditsSurviveTheRoundTrip(t *testing.T) {
	t.Parallel()
	line := rapid.SampledFrom([]string{"", " ", "  ", "a", "a ", "b\t", "\r", "c\r", "same"})
	text := func(t *rapid.T, label string) string {
		lines := rapid.SliceOfN(line, 0, 12).Draw(t, label)
		s := strings.Join(lines, "\n")
		if rapid.Bool().Draw(t, label+" ends in a newline") {
			s += "\n"
		}
		return s
	}
	rapid.Check(t, func(rt *rapid.T) {
		before, after := text(rt, "before"), text(rt, "after")
		if before == after {
			after += "x\n"
		}
		checkRoundTrip(t, map[string]file{"doc.txt": {body: before}}, func(d string) { write(t, d, "doc.txt", after) })
	})
}

func writeTree(t *testing.T, dir string, files map[string]file) {
	t.Helper()
	for name, f := range files {
		write(t, dir, name, f.body)
		if f.exec {
			chmod(t, dir, name, 0o755)
		}
	}
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func chmod(t *testing.T, dir, name string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(filepath.Join(dir, name), mode); err != nil {
		t.Fatal(err)
	}
}

// readTree reads every file but .git, with its executable bit.
func readTree(t *testing.T, dir string) map[string]file {
	t.Helper()
	out := map[string]file{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(path) //nolint:gosec // G304: a path inside the test's temp dir
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		out[rel] = file{body: string(b), exec: info.Mode()&0o100 != 0}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func clip(s string) string {
	if len(s) > 120 {
		return s[:60] + "..." + s[len(s)-60:]
	}
	return s
}

func clipPatch(p []byte) string { return clip(string(p)) }
