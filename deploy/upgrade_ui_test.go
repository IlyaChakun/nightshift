package deploy_test

import (
	"strings"
	"testing"
)

// uiRepo is an upgrade repository whose running release is tagged old-tag and whose main holds
// one more commit changing the given files.
func uiRepo(t *testing.T, files ...string) *upgradeRepo {
	t.Helper()
	r := newUpgradeRepo(t)
	r.git("tag", "old-tag")
	r.write(r.dir, "scripts/ui-image-check.sh", "#!/bin/sh\necho \"ui-image-check\" >>\"$CALLS\"\nexit \"${UI_CHECK_EXIT:-0}\"\n")
	for _, f := range files {
		r.write(r.dir, f, "x\n")
	}
	r.write(r.bin, "curl", "#!/bin/sh\necho \"curl $*\" >>\"$CALLS\"\n")
	r.git("add", "-A")
	r.git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "change")
	r.git("fetch", "-q", "origin")
	return r
}

// A change only to the web UI restarts the ui service from a new tag; the core, the worker and
// the development stack are not touched, so no job waits (ADR 0036).
func TestAUIOnlyChangeRestartsOnlyTheUI(t *testing.T) {
	t.Parallel()
	r := uiRepo(t, "ui/src/app.tsx", "deploy/ui/nginx.conf")
	// The stand-in image check lives under scripts/, outside the UI paths: keep it on the base.
	r.git("tag", "-f", "old-tag", "HEAD")
	r.write(r.dir, "ui/src/app.tsx", "y\n")
	r.git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-am", "ui")
	r.git("fetch", "-q", "origin")
	out, calls, err := r.runWith("NIGHTSHIFT_UI_URL=http://ui.test/", "--ui-only")
	if err != nil {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
	tag := ""
	for l := range strings.FieldsSeq(r.git("tag")) {
		if strings.HasPrefix(l, "factory-stable-") {
			tag = l
		}
	}
	check, ui := strings.Index(calls, "ui-image-check"), strings.Index(calls, "stable ui "+tag)
	if tag == "" || check < 0 || ui < check || !strings.Contains(calls, "curl -fsS -o /dev/null --max-time 5 http://ui.test/") {
		t.Fatalf("tag %q:\n%s", tag, calls)
	}
	for _, not := range []string{"drill", "stable up", "stable compose stop worker", "docker compose"} {
		if strings.Contains(calls, not) {
			t.Errorf("a UI-only update called %q:\n%s", not, calls)
		}
	}
}

// A commit that changes more than the UI goes through the full upgrade; nothing is tagged.
func TestAUIOnlyUpdateRefusesOtherChanges(t *testing.T) {
	t.Parallel()
	r := uiRepo(t, "ui/src/app.tsx", "internal/control/flow/x.go")
	out, calls, err := r.run("--ui-only")
	if err == nil || !strings.Contains(out, "changes more than the web UI") || !strings.Contains(out, "internal/control/flow/x.go") ||
		strings.Contains(calls, "stable ui") || strings.Contains(r.git("tag"), "factory-stable-") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}

// A UI that does not answer is replaced by the one before it.
func TestAUIThatDoesNotAnswerIsRolledBack(t *testing.T) {
	t.Parallel()
	r := uiRepo(t, "ui/src/app.tsx")
	r.git("tag", "-f", "old-tag", "HEAD")
	r.write(r.dir, "ui/src/app.tsx", "y\n")
	r.git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-am", "ui")
	r.git("fetch", "-q", "origin")
	r.write(r.bin, "curl", "#!/bin/sh\nexit 7\n")
	out, calls, err := r.runWith("NIGHTSHIFT_UI_POLL_SECONDS=0", "--ui-only")
	if err == nil || !strings.Contains(calls, "stable ui old-tag") || !strings.Contains(out, "old-tag runs again") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}

// A core file moved into ui/ is still a core change (review of B2: git diff follows renames).
func TestAUIOnlyUpdateSeesAFileMovedIntoTheUI(t *testing.T) {
	t.Parallel()
	r := uiRepo(t, "internal/core.go", "ui/keep")
	r.git("tag", "-f", "old-tag", "HEAD")
	r.git("mv", "internal/core.go", "ui/core.go")
	r.git("-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "move")
	r.git("fetch", "-q", "origin")
	out, calls, err := r.run("--ui-only")
	if err == nil || !strings.Contains(out, "internal/core.go") || strings.Contains(calls, "stable ui") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}

// A commit older than the running release is refused, so older screens never come back.
func TestAUIOnlyUpdateRefusesAnOlderCommit(t *testing.T) {
	t.Parallel()
	r := uiRepo(t, "ui/src/app.tsx")
	r.git("tag", "-f", "old-tag", "HEAD")
	older := strings.TrimSpace(r.git("rev-parse", "HEAD~1"))
	out, calls, err := r.run("--ui-only", older)
	if err == nil || !strings.Contains(out, "does not follow the running release") || strings.Contains(calls, "stable ui") {
		t.Fatalf("%v: %s\n%s", err, out, calls)
	}
}
