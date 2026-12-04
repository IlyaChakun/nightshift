package trustedgit_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/assurance/policy"
	"github.com/ilyachakun/nightshift/internal/control/trustedgit"
)

func sh(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // test helper with fixed arguments
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), //nolint:forbidigo // git must be found
		"HOME=/nonexistent", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.test", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.test",
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// origin makes a repository with one commit.
func origin(t *testing.T) (dir, sha string) {
	t.Helper()
	dir = t.TempDir()
	sh(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-q", "-m", "init")
	return dir, sh(t, dir, "rev-parse", "HEAD")
}

// The worker reads mirrors that another user owns. Git's test switch makes every repository
// look that way. Newer git versions hand -c to the reading process, so the checkout alone
// passes there even without the fix: the recorded arguments pin the option the worker's older
// git needs. The directory name checks the quoting.
func TestCheckoutOfAMirrorOwnedByAnotherUser(t *testing.T) {
	t.Parallel()
	up, base := origin(t)
	g := &trustedgit.Git{Dir: filepath.Join(t.TempDir(), "it's mirrors")}
	if err := os.MkdirAll(g.Dir, 0o750); err != nil {
		t.Fatal(err)
	}
	mirror, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	wrapper, args := filepath.Join(t.TempDir(), "git"), filepath.Join(t.TempDir(), "args")
	script := "#!/bin/sh\ncase \"$*\" in *' clone '*) export GIT_TEST_ASSUME_DIFFERENT_OWNER=1\n" +
		"printf '%s\\n' \"$@\" >'" + args + "' ;; esac\nexec git \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil { //nolint:gosec // G306: the test runs this script
		t.Fatal(err)
	}
	g.Bin = wrapper
	if err := g.Checkout(t.Context(), mirror, filepath.Join(t.TempDir(), "task"), base); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(args) //nolint:gosec // G304: a path inside the test's temporary directory
	if err != nil {
		t.Fatal(err)
	}
	quoted := "'safe.directory=" + strings.ReplaceAll(mirror, "'", `'\''`) + "'"
	if want := "--upload-pack=git -c " + quoted + " upload-pack\n"; !strings.Contains(string(got), want) {
		t.Fatalf("the reading process is not told to trust the mirror: %s", got)
	}
}

func TestMirrorCheckoutPatchPush(t *testing.T) {
	t.Parallel()
	up, base := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir(), Guard: guard(t)}
	ctx := t.Context()

	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	// A second call fetches instead of failing.
	if _, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "task-1")
	if err := g.Checkout(ctx, mirror, dest, base); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "a.txt")) //nolint:gosec // a path inside the test temp dir
	if err != nil || string(b) != "one\n" {
		t.Fatalf("checkout: %q %v", b, err)
	}
	if err := os.WriteFile(filepath.Join(dest, "a.txt"), []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	patch := sh(t, dest, "diff") + "\n"

	sha, err := g.ApplyPatch(ctx, mirror, "ns/1", base, []byte(patch), trustedgit.Identity{Name: "nightshift", Email: "ns@example.test"}, "feat: two")
	if err != nil {
		t.Fatal(err)
	}
	if got := sh(t, mirror, "rev-parse", "refs/heads/ns/1"); got != sha {
		t.Fatalf("branch %s, commit %s", got, sha)
	}
	if err := g.Push(ctx, mirror, up, "ns/1", trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}
	if got := sh(t, up, "rev-parse", "refs/heads/ns/1"); got != sha {
		t.Fatalf("pushed %s, want %s", got, sha)
	}
	// A second round replaces the branch on the remote.
	if err := os.WriteFile(filepath.Join(dest, "a.txt"), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	patch = sh(t, dest, "diff") + "\n"
	sha2, err := g.ApplyPatch(ctx, mirror, "ns/1", base, []byte(patch), trustedgit.Identity{Name: "nightshift", Email: "ns@example.test"}, "feat: three")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Push(ctx, mirror, up, "ns/1", trustedgit.Auth{}); err != nil {
		t.Fatalf("second push: %v", err)
	}
	if got := sh(t, up, "rev-parse", "refs/heads/ns/1"); got != sha2 {
		t.Fatalf("pushed %s, want %s", got, sha2)
	}
}

func guard(t *testing.T) func(context.Context, string, string, []string) error {
	t.Helper()
	c, err := policy.NewConstitution(nil)
	if err != nil {
		t.Fatal(err)
	}
	return func(_ context.Context, _, _ string, paths []string) error { return c.Check(paths) }
}

// TestPatchOnProtectedPathIsRejected covers a plain edit and a rename into a protected path;
// the branch must not exist afterwards.
func TestPatchOnProtectedPathIsRejected(t *testing.T) {
	t.Parallel()
	up, base := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir(), Guard: guard(t)}
	ctx := t.Context()
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(dest string){
		"new workflow": func(dest string) {
			if err := os.MkdirAll(filepath.Join(dest, ".github", "workflows"), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dest, ".github", "workflows", "x.yml"), []byte("on: push\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"rename into AGENTS.md": func(dest string) { sh(t, dest, "mv", "a.txt", "AGENTS.md") },
	} {
		dest := filepath.Join(t.TempDir(), "task")
		if err := g.Checkout(ctx, mirror, dest, base); err != nil {
			t.Fatal(err)
		}
		change(dest)
		sh(t, dest, "add", "-A")
		patch := sh(t, dest, "diff", "--cached", "-M") + "\n"
		_, err := g.ApplyPatch(ctx, mirror, "ns/9", base, []byte(patch), trustedgit.Identity{Name: "nightshift", Email: "ns@example.test"}, "x")
		if !errors.Is(err, policy.ErrProtected) {
			t.Errorf("%s: %v", name, err)
		}
		if out, err := exec.CommandContext(ctx, "git", "-C", mirror, "rev-parse", "--verify", "-q", "refs/heads/ns/9").CombinedOutput(); err == nil { //nolint:gosec // test with a temp directory
			t.Errorf("%s: the branch exists: %s", name, out)
		}
	}
}

func TestPatchWithoutGuardIsRefused(t *testing.T) {
	t.Parallel()
	g := &trustedgit.Git{Dir: t.TempDir()}
	if _, err := g.ApplyPatch(t.Context(), "m", "ns/1", strings.Repeat("a", 40), []byte("x"), trustedgit.Identity{}, "x"); err == nil {
		t.Error("a patch was applied without a guard")
	}
}

func TestRejectsBadInput(t *testing.T) {
	t.Parallel()
	g := &trustedgit.Git{Dir: t.TempDir()}
	ctx := t.Context()
	for _, repo := range []string{"", "../x", "a/../b", "-flag", "a/b/c"} {
		if _, err := g.MirrorPath(repo); err == nil {
			t.Errorf("repo %q accepted", repo)
		}
	}
	if err := g.Checkout(ctx, "m", filepath.Join(t.TempDir(), "d"), "--upload-pack=x"); err == nil {
		t.Error("a bad sha was accepted")
	}
	if _, err := g.ApplyPatch(ctx, "m", "main", strings.Repeat("a", 40), nil, trustedgit.Identity{}, "x"); err == nil {
		t.Error("a branch outside ns/ was accepted")
	}
	if err := g.Push(ctx, "m", "r", "../x", trustedgit.Auth{}); err == nil {
		t.Error("a bad push branch was accepted")
	}
}

// commitFile commits a file in a working repository.
func commitFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-q", "-m", "change "+name)
}

func TestRebaseOnAMovedBase(t *testing.T) {
	t.Parallel()
	up, base := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir(), Guard: guard(t)}
	ctx := t.Context()
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	// The task branch adds b.txt; then main moves on in another file.
	sh(t, up, "checkout", "-q", "-b", "ns/1")
	commitFile(t, up, "b.txt", "task\n")
	sh(t, up, "checkout", "-q", "main")
	commitFile(t, up, "c.txt", "other\n")
	if _, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}
	id := trustedgit.Identity{Name: "nightshift", Email: "ns@example.test"}

	got, err := g.Rebase(ctx, mirror, "ns/1", "main", sh(t, mirror, "rev-parse", "refs/heads/ns/1"), id)
	if err != nil || got.Conflict || !got.Identical || got.SHA == "" {
		t.Fatalf("clean rebase: %+v %v", got, err)
	}
	if parent := sh(t, mirror, "rev-parse", "refs/heads/ns/1~1"); parent != sh(t, mirror, "rev-parse", "refs/heads/main") {
		t.Fatalf("the branch is not on top of main: %s (base %s)", parent, base)
	}

	// A conflicting change on main: the branch stays where it was.
	sh(t, up, "checkout", "-q", "ns/1")
	commitFile(t, up, "a.txt", "task edit\n")
	sh(t, up, "checkout", "-q", "main")
	commitFile(t, up, "a.txt", "main edit\n")
	if _, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}
	before := sh(t, mirror, "rev-parse", "refs/heads/ns/1")
	got, err = g.Rebase(ctx, mirror, "ns/1", "main", before, id)
	if err != nil || !got.Conflict || got.SHA != "" {
		t.Fatalf("conflict: %+v %v", got, err)
	}
	if sh(t, mirror, "rev-parse", "refs/heads/ns/1") != before {
		t.Fatal("a conflicting rebase moved the branch")
	}
	if _, err := g.Rebase(ctx, mirror, "main", "main", base, id); err == nil {
		t.Fatal("a branch outside ns/ was rebased")
	}
}

func TestRebasePublicationPreservesAConcurrentBranchUpdate(t *testing.T) {
	t.Parallel()
	up, _ := origin(t)
	sh(t, up, "checkout", "-qb", "ns/1")
	commitFile(t, up, "task.txt", "task\n")
	approved := sh(t, up, "rev-parse", "HEAD")
	sh(t, up, "checkout", "-q", "main")
	commitFile(t, up, "base.txt", "base\n")
	g := &trustedgit.Git{Dir: t.TempDir(), Guard: guard(t)}
	ctx := t.Context()
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := g.Rebase(ctx, mirror, "ns/1", "main", approved, trustedgit.Identity{Name: "test", Email: "test@example.test"})
	if err != nil || res.Conflict {
		t.Fatalf("rebase = %+v, err = %v", res, err)
	}
	sh(t, up, "checkout", "-q", "ns/1")
	commitFile(t, up, "new.txt", "updated\n")
	current := sh(t, up, "rev-parse", "HEAD")
	sh(t, up, "checkout", "-q", "main")
	if err := g.PushRebase(ctx, mirror, up, "ns/1", approved, res.SHA, trustedgit.Auth{}); err == nil {
		t.Fatal("expected the remote to reject the stale lease")
	}
	if head := sh(t, up, "rev-parse", "ns/1"); head != current {
		t.Fatalf("remote head = %s, want %s", head, current)
	}
}

func TestChangesListsPathsAndLines(t *testing.T) {
	t.Parallel()
	up, _ := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir(), Guard: guard(t)}
	ctx := t.Context()
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	sh(t, up, "checkout", "-q", "-b", "ns/2")
	sh(t, up, "mv", "a.txt", "b.txt")
	commitFile(t, up, "c.txt", "x\ny\n")
	if _, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}
	paths, lines, err := g.Changes(ctx, mirror, "main", "ns/2")
	if err != nil {
		t.Fatal(err)
	}
	// A rename counts as both paths, so a move into a protected path cannot hide.
	for _, want := range []string{"a.txt", "b.txt", "c.txt"} {
		if !slices.Contains(paths, want) {
			t.Errorf("paths %v lack %s", paths, want)
		}
	}
	if lines != 4 {
		t.Errorf("lines = %d, want 4 (one removed, one added, two added)", lines)
	}
	if _, _, err := g.Changes(ctx, mirror, "main", "../x"); err == nil {
		t.Error("a bad branch was accepted")
	}
}

func TestShowReadsAFileAtACommit(t *testing.T) {
	t.Parallel()
	up, base := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir(), Guard: guard(t)}
	ctx := t.Context()
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	if body, ok, err := g.Show(ctx, mirror, base, "a.txt"); err != nil || !ok || body != "one" {
		t.Fatalf("a.txt: %q %v %v", body, ok, err)
	}
	if _, ok, err := g.Show(ctx, mirror, base, ".nightshift/project.yaml"); err != nil || ok {
		t.Fatalf("a missing file: %v %v", ok, err)
	}
	if _, _, err := g.Show(ctx, t.TempDir(), base, ".nightshift/project.yaml"); err == nil {
		t.Fatal("an unreadable mirror must return an error")
	}
	if _, _, err := g.Show(ctx, mirror, base, "../etc/passwd"); err == nil {
		t.Fatal("a path outside the repository was accepted")
	}
	if k, err := g.ObjectKind(ctx, mirror, base, "a.txt"); err != nil || k != "blob" {
		t.Fatalf("a.txt is %q (%v)", k, err)
	}
	if k, err := g.ObjectKind(ctx, mirror, base, "missing.md"); err != nil || k != "" {
		t.Fatalf("a missing path is %q (%v)", k, err)
	}
	if ok, err := g.IsRegularFile(ctx, mirror, base, "a.txt"); err != nil || !ok {
		t.Fatalf("a.txt is not a regular file: %v %v", ok, err)
	}
	if ok, err := g.IsRegularFile(ctx, mirror, base, "missing.md"); err != nil || ok {
		t.Fatalf("a missing path is a regular file: %v %v", ok, err)
	}
}

// After Docker stopped mid-fetch every written ref of a mirror was an empty file, and the
// merge train retried on it forever.
func TestBrokenMirrorIsClonedAgain(t *testing.T) {
	t.Parallel()
	up, _ := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir()}
	mirror, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(mirror, "packed-refs")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	broken := filepath.Join(mirror, "refs", "heads", "main")
	if err := os.MkdirAll(filepath.Dir(broken), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(broken, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatalf("a broken mirror was not recovered: %v", err)
	}
	if _, err := g.Rev(t.Context(), mirror, "main"); err != nil {
		t.Errorf("main is not back: %v", err)
	}
}

// A code host publishes the commits of pull requests from forks under refs/pull. They must
// reach neither the mirror nor the checkout an agent reads.
func TestForeignRefsStayOutOfTheMirror(t *testing.T) {
	t.Parallel()
	tests := map[string]bool{"new mirror": false, "mirror cloned with every ref": true}
	for name, legacy := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			up, base, forked := originWithFork(t)
			g := &trustedgit.Git{Dir: t.TempDir()}
			if legacy {
				oldMirror(t, g, up)
			}
			for range 2 { // the first call clones or repairs, the second fetches
				mirrorAndCheckout(t, g, up, base, forked)
			}
		})
	}
}

// mirrorAndCheckout refreshes the mirror, checks base out of it and fails when either holds
// anything but the branches and tags of the origin.
func mirrorAndCheckout(t *testing.T, g *trustedgit.Git, up, base string, forked []string) {
	t.Helper()
	mirror, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "task")
	if err := g.Checkout(t.Context(), mirror, dest, base); err != nil {
		t.Fatal(err)
	}
	lacksObjects(t, []string{mirror, dest}, forked...)
	want := "refs/heads/main\nrefs/tags/v1"
	if got := sh(t, mirror, "for-each-ref", "--format=%(refname)"); got != want {
		t.Fatalf("refs %q, want %q", got, want)
	}
}

// A service that starts must clean old mirrors before the worker reads them, with or without
// the remote, and must not lose a branch that was never pushed.
func TestOldMirrorsAreConvertedWithoutTheRemote(t *testing.T) {
	t.Parallel()
	tests := map[string]bool{"foreign refs": false, "foreign refs already deleted": true}
	for name, refsDeleted := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			up, base, forked := originWithFork(t)
			g := &trustedgit.Git{Dir: t.TempDir()}
			mirror := oldMirror(t, g, up)
			sh(t, mirror, "update-ref", "refs/heads/ns/1", base)
			if refsDeleted { // the objects stay behind
				sh(t, mirror, "update-ref", "-d", "refs/pull/1/head")
			}
			if err := g.ConvertMirrors(t.Context()); err != nil {
				t.Fatal(err)
			}
			lacksObjects(t, []string{mirror}, forked...)
			want := "refs/heads/main\nrefs/heads/ns/1\nrefs/tags/v1"
			if got := sh(t, mirror, "for-each-ref", "--format=%(refname)"); got != want {
				t.Fatalf("refs %q, want %q", got, want)
			}
		})
	}
}

func TestUnreachableRemoteKeepsAnOldMirror(t *testing.T) {
	t.Parallel()
	up, _, forked := originWithFork(t)
	g := &trustedgit.Git{Dir: t.TempDir()}
	mirror := oldMirror(t, g, up)
	if _, err := g.EnsureMirror(t.Context(), "example/app", filepath.Join(t.TempDir(), "gone"), trustedgit.Auth{}); err == nil {
		t.Fatal("fetch from a missing remote succeeded")
	}
	if _, err := g.Rev(t.Context(), mirror, "main"); err != nil {
		t.Errorf("the mirror is gone: %v", err)
	}
	lacksObjects(t, []string{mirror}, forked...)
}

// A job and the service start both reach an old mirror at once.
func TestParallelUsersOfAnOldMirrorLeaveOneCleanMirror(t *testing.T) {
	t.Parallel()
	up, _, forked := originWithFork(t)
	g := &trustedgit.Git{Dir: t.TempDir()}
	mirror := oldMirror(t, g, up)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for range 8 {
		wg.Go(func() {
			_, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
			errs <- err
		})
		wg.Go(func() { errs <- (&trustedgit.Git{Dir: g.Dir}).ConvertMirrors(t.Context()) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	lacksObjects(t, []string{mirror}, forked...)
	if left, _ := filepath.Glob(mirror + ".*"); !slices.Equal(left, []string{mirror + ".lock"}) {
		t.Errorf("leftovers: %v", left)
	}
}

// The service stopped between the two renames of a swap. The remote is gone, so only a
// restore, not a new clone, can bring the mirror and its unpushed branch back.
func TestMirrorLeftUnderItsOldNameIsRestored(t *testing.T) {
	t.Parallel()
	tests := map[string]func(ctx context.Context, g *trustedgit.Git, gone string) error{
		"at startup": func(ctx context.Context, g *trustedgit.Git, _ string) error { return g.ConvertMirrors(ctx) },
		"at the next use": func(ctx context.Context, g *trustedgit.Git, gone string) error {
			if _, err := g.EnsureMirror(ctx, "example/app", gone, trustedgit.Auth{}); err == nil {
				return errors.New("fetch from a missing remote succeeded")
			}
			return nil
		},
	}
	for name, use := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			up, base := origin(t)
			g := &trustedgit.Git{Dir: t.TempDir()}
			mirror, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
			if err != nil {
				t.Fatal(err)
			}
			sh(t, mirror, "update-ref", "refs/heads/kept", base)
			if err := os.Rename(mirror, mirror+".old"); err != nil {
				t.Fatal(err)
			}
			if err := use(t.Context(), g, filepath.Join(t.TempDir(), "gone")); err != nil {
				t.Fatal(err)
			}
			sh(t, mirror, "rev-parse", "--verify", "refs/heads/kept")
		})
	}
}

func TestStartupDoesNotRestoreAMirrorAnotherWriterIsSwapping(t *testing.T) {
	t.Parallel()
	up, _ := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir()}
	mirror, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(mirror+".lock", os.O_RDWR, 0o600) //nolint:gosec // a path inside the test temp dir
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(mirror, mirror+".old"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if err := g.ConvertMirrors(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("want to wait for the lock, got %v", err)
	}
	if _, err := os.Stat(mirror + ".old"); err != nil {
		t.Errorf("the mirror was moved under its holder: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}

// A mirror that cannot be converted, here for a missing object, must not stay where the worker
// reads it.
func TestMirrorThatCannotBeConvertedIsMovedAside(t *testing.T) {
	t.Parallel()
	up, _, forked := originWithFork(t)
	g := &trustedgit.Git{Dir: t.TempDir()}
	mirror := oldMirror(t, g, up)
	blob := sh(t, up, "rev-parse", "main:a.txt")
	if err := os.Remove(filepath.Join(mirror, "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	if err := g.ConvertMirrors(t.Context()); err == nil {
		t.Fatal("converted a mirror that lacks an object")
	}
	if _, err := os.Stat(mirror); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the mirror is still in place: %v", err)
	}
	if kept, _ := filepath.Glob(mirror + ".unconverted-*"); len(kept) != 1 {
		t.Errorf("kept copies: %v", kept)
	}
	if left, _ := filepath.Glob(mirror + ".new"); len(left) != 0 {
		t.Errorf("a failed clone was left behind: %v", left)
	}
	if _, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}
	lacksObjects(t, []string{mirror}, forked...)
}

func TestCheckoutWaitsOutASwap(t *testing.T) {
	t.Parallel()
	up, base := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir()}
	mirror, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(mirror, mirror+".old"); err != nil {
		t.Fatal(err)
	}
	back := make(chan error, 1)
	time.AfterFunc(500*time.Millisecond, func() { back <- os.Rename(mirror+".old", mirror) })
	if err := g.Checkout(t.Context(), mirror, filepath.Join(t.TempDir(), "task"), base); err != nil {
		t.Error(err)
	}
	if err := <-back; err != nil {
		t.Fatal(err)
	}
}

// oldMirror clones the origin as a git mirror, with every ref.
func oldMirror(t *testing.T, g *trustedgit.Git, up string) string {
	t.Helper()
	mirror, err := g.MirrorPath("example/app")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(mirror), 0o750); err != nil {
		t.Fatal(err)
	}
	sh(t, g.Dir, "clone", "-q", "--mirror", up, mirror)
	return mirror
}

func TestHealthyMirrorIsFetchedNotClonedAgain(t *testing.T) {
	t.Parallel()
	up, _, _ := originWithFork(t)
	g := &trustedgit.Git{Dir: t.TempDir()}
	mirror, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(mirror, "marker")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("the mirror was cloned again: %v", err)
	}
}

// originWithFork is an origin whose refs/pull holds a commit no branch reaches; forked names
// that commit and its new file.
func originWithFork(t *testing.T) (dir, base string, forked []string) {
	t.Helper()
	dir, base = origin(t)
	sh(t, dir, "tag", "v1")
	sh(t, dir, "checkout", "-q", "-b", "fork")
	commitFile(t, dir, "evil.txt", "from a fork\n")
	forked = []string{sh(t, dir, "rev-parse", "HEAD"), sh(t, dir, "rev-parse", "HEAD:evil.txt")}
	sh(t, dir, "update-ref", "refs/pull/1/head", forked[0])
	sh(t, dir, "checkout", "-q", "main")
	sh(t, dir, "branch", "-q", "-D", "fork")
	return dir, base, forked
}

// lacksObjects fails when a repository holds any of the objects, reachable or not.
func lacksObjects(t *testing.T, dirs []string, ids ...string) {
	t.Helper()
	for _, dir := range dirs {
		objects := sh(t, dir, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)")
		for _, id := range ids {
			if strings.Contains(objects, id) {
				t.Fatalf("%s holds the object %s", dir, id)
			}
		}
	}
}

// An unreachable remote says nothing about the mirror, which must be kept.
func TestUnreachableRemoteKeepsTheMirror(t *testing.T) {
	t.Parallel()
	g := &trustedgit.Git{Dir: t.TempDir()}
	up, _ := origin(t)
	mirror, err := g.EnsureMirror(t.Context(), "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.EnsureMirror(t.Context(), "example/app", filepath.Join(t.TempDir(), "gone"), trustedgit.Auth{}); err == nil {
		t.Fatal("fetch from a missing remote succeeded")
	}
	if left, _ := filepath.Glob(mirror + ".broken-*"); len(left) != 0 {
		t.Errorf("a healthy mirror was moved aside: %v", left)
	}
}

// TestProjectProtectedPathsHoldThroughApplyPatch runs the project guard on a real mirror: a
// path from project.yaml `protected` at the base commit is refused, others go through.
func TestProjectProtectedPathsHoldThroughApplyPatch(t *testing.T) {
	t.Parallel()
	up, _ := origin(t)
	if err := os.MkdirAll(filepath.Join(up, ".nightshift"), 0o750); err != nil {
		t.Fatal(err)
	}
	commitFile(t, up, ".nightshift/project.yaml", "protected: [docs/legal/**]\n")
	base := sh(t, up, "rev-parse", "HEAD")
	g := &trustedgit.Git{Dir: t.TempDir()}
	g.Guard = policy.ProjectGuard(g.Show)
	ctx := t.Context()
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	patchFor := func(file string) []byte {
		dest := filepath.Join(t.TempDir(), "task")
		if err := g.Checkout(ctx, mirror, dest, base); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dest, file)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dest, file), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		sh(t, dest, "add", "-A")
		return []byte(sh(t, dest, "diff", "--cached") + "\n")
	}
	id := trustedgit.Identity{Name: "nightshift", Email: "ns@example.test"}
	if _, err := g.ApplyPatch(ctx, mirror, "ns/7", base, patchFor("docs/legal/terms.md"), id, "x"); !errors.Is(err, policy.ErrProtected) {
		t.Errorf("a project-protected path was accepted: %v", err)
	}
	if _, err := g.ApplyPatch(ctx, mirror, "ns/8", base, patchFor("src/ok.txt"), id, "x"); err != nil {
		t.Errorf("an ordinary path was refused: %v", err)
	}
}

// TestRebaseRechecksProtectionOfAMovedBase: a path becomes protected on main while a task
// branch that changes it is open. The rebase must not store such a branch; it reports a
// conflict, so the task goes back to the Builder, and the branch stays where it was.
func TestRebaseRechecksProtectionOfAMovedBase(t *testing.T) {
	t.Parallel()
	up, _ := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir()}
	g.Guard = policy.ProjectGuard(g.Show)
	ctx := t.Context()
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	sh(t, up, "checkout", "-q", "-b", "ns/1")
	if err := os.MkdirAll(filepath.Join(up, "docs", "legal"), 0o750); err != nil {
		t.Fatal(err)
	}
	commitFile(t, up, "docs/legal/terms.md", "task\n")
	sh(t, up, "checkout", "-q", "main")
	if err := os.MkdirAll(filepath.Join(up, ".nightshift"), 0o750); err != nil {
		t.Fatal(err)
	}
	commitFile(t, up, ".nightshift/project.yaml", "protected: [docs/legal/**]\n")
	if _, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}
	before := sh(t, mirror, "rev-parse", "refs/heads/ns/1")
	id := trustedgit.Identity{Name: "nightshift", Email: "ns@example.test"}
	got, err := g.Rebase(ctx, mirror, "ns/1", "main", before, id)
	if err != nil || !got.Conflict || got.SHA != "" {
		t.Fatalf("a branch on a newly protected path was rebased: %+v %v", got, err)
	}
	if sh(t, mirror, "rev-parse", "refs/heads/ns/1") != before {
		t.Fatal("the branch moved")
	}
	// A branch that already landed on main changes nothing and is not rejected.
	sh(t, up, "checkout", "-q", "-b", "ns/2")
	commitFile(t, up, "other.txt", "x\n")
	sh(t, up, "checkout", "-q", "main")
	sh(t, up, "merge", "-q", "--ff-only", "ns/2")
	if _, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{}); err != nil {
		t.Fatal(err)
	}
	if got, err := g.Rebase(ctx, mirror, "ns/2", "main", sh(t, mirror, "rev-parse", "refs/heads/ns/2"), id); err != nil || got.Conflict {
		t.Fatalf("a branch already in the base was rejected: %+v %v", got, err)
	}
}

// A zero Git once embedded a nil *gitops.Git and panicked on first use; now each entry point
// that touches the repos directory reports the missing directory instead.
func TestZeroGitFailsWithAnError(t *testing.T) {
	t.Parallel()
	var g trustedgit.Git
	if _, err := g.EnsureMirror(t.Context(), "example/app", t.TempDir(), trustedgit.Auth{}); err == nil || !strings.Contains(err.Error(), "no repos directory") {
		t.Errorf("EnsureMirror: %v", err)
	}
	if err := g.ConvertMirrors(t.Context()); err == nil || !strings.Contains(err.Error(), "no repos directory") {
		t.Errorf("ConvertMirrors: %v", err)
	}
}

// A branch left behind by its base carries its change to the current base: applied three-way,
// a line both changed gets conflict markers for the agent, a file only the branch changed
// applies cleanly (market-brain task 1068, 2026-12-04).
func TestBranchChangeMovesOntoTheCurrentBase(t *testing.T) {
	t.Parallel()
	up, _ := origin(t)
	g := &trustedgit.Git{Dir: t.TempDir(), Guard: guard(t)}
	ctx := t.Context()
	sh(t, up, "checkout", "-q", "-b", "ns/3")
	commitFile(t, up, "notes.md", "from the task\n")
	commitFile(t, up, "own.txt", "only the task\n")
	sh(t, up, "checkout", "-q", "main")
	commitFile(t, up, "notes.md", "from the sibling\n")
	mirror, err := g.EnsureMirror(ctx, "example/app", up, trustedgit.Auth{})
	if err != nil {
		t.Fatal(err)
	}
	patch, both, err := g.BranchChange(ctx, mirror, "main", "ns/3")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(both, []string{"notes.md"}) {
		t.Fatalf("both changed %v, want [notes.md]", both)
	}
	if !strings.Contains(string(patch), "+from the task") || strings.Contains(string(patch), "from the sibling") {
		t.Fatalf("the patch is not the branch's own change: %s", patch)
	}

	work := filepath.Join(t.TempDir(), "w")
	sh(t, filepath.Dir(work), "clone", "-q", up, work)
	if err := g.Apply(ctx, work, patch); err == nil {
		t.Fatal("a conflicting patch applied without three-way")
	}
	conflicts, err := g.ApplyWithConflicts(ctx, work, patch)
	if err != nil || !slices.Equal(conflicts, []string{"notes.md"}) {
		t.Fatalf("conflicts %v, %v; want [notes.md]", conflicts, err)
	}
	notes, _ := fs.ReadFile(os.DirFS(work), "notes.md")
	if !strings.Contains(string(notes), "<<<<<<<") || !strings.Contains(string(notes), "from the task") || !strings.Contains(string(notes), "from the sibling") {
		t.Fatalf("notes.md lacks the conflict: %s", notes)
	}
	if own, _ := fs.ReadFile(os.DirFS(work), "own.txt"); string(own) != "only the task\n" {
		t.Fatalf("own.txt = %q", own)
	}
	if _, _, err := g.BranchChange(ctx, mirror, "main", "../x"); err == nil {
		t.Error("a bad branch was accepted")
	}
}
