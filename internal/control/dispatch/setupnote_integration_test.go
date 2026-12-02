package dispatch_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/flow"
)

// commit puts files on the main branch of the rig's upstream repository.
func (r *rig) commit(files map[string]string) {
	r.t.Helper()
	for name, body := range files {
		p := filepath.Join(r.up, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
	gitIn(r.t, r.up, "add", ".")
	gitIn(r.t, r.up, "commit", "-q", "-m", "setup")
}

// Lead learns the protected paths and the pinned toolchain before it writes a spec, so the first
// code step of a project asks the owner for them instead of failing in Builder (task #1038).
func TestLeadPromptNamesTheProtectedPathsAndTheToolchain(t *testing.T) {
	r, _ := leadRig(t)
	r.commit(map[string]string{
		".nightshift/project.yaml": "name: app\nstack: [docs]\nprotected: [\"db/migrations/**\"]\nverify: scripts/verify.sh\n",
		"mise.toml":                "# tools\n[env]\nX = \"1\"\n",
	})
	r.advance()
	p := string(r.leadJob().Payload)
	for _, want := range []string{"Makefile", "mise.toml", ".github/**", "db/migrations/**", "scripts/verify.sh", "this project pins nothing", "separate pull request"} {
		if !strings.Contains(p, want) {
			t.Fatalf("Lead's prompt lacks %q: %s", want, p)
		}
	}
}

func TestLeadPromptNamesThePinnedTools(t *testing.T) {
	r, _ := leadRig(t)
	r.commit(map[string]string{"mise.toml": "[tools]\ngo = \"1.27.4\"\n\"npm:prettier\" = \"3\"\n"})
	r.advance()
	if p := string(r.leadJob().Payload); !strings.Contains(p, "this project pins go, npm:prettier.") {
		t.Fatalf("Lead's prompt: %s", p)
	}
}

// The criteria of spec v4 of task #1038: Builder was to add the CI workflow and the project stack.
const specWithProtectedWork = `{"title":"feat: Go skeleton","goal":"A Go service skeleton for the CSV export, with a health check.","prd_path":"docs/prd/skeleton.md",
 "acceptance_criteria":[{"id":"AC-1","given":"a fresh clone","when":"make verify runs","then":"go test passes"},
  {"id":"AC-2","given":"a pull request","when":"CI runs","then":".github/workflows/ci.yml runs make verify, and .nightshift/project.yaml lists the go stack"}],
 "tasks":[{"id":"T-1","title":"feat: Go skeleton"}]}`

func TestASpecThatGivesBuilderAProtectedChangeGoesBackOnce(t *testing.T) {
	r, rec := leadRig(t)
	r.advance()
	r.leadSays(specReply(specWithProtectedWork))
	r.advance()
	if r.countEvents("lead.rejected") != 1 || flow.State(r.task.State) != flow.Grilling {
		t.Fatalf("not sent back: %d rejections, state %s", r.countEvents("lead.rejected"), r.task.State)
	}
	r.advance()
	if p := string(r.leadJob().Payload); !strings.Contains(p, "protected paths that Builder's patch may not touch: .github/workflows/ci.yml, .nightshift/project.yaml") {
		t.Fatalf("Lead's prompt lacks the reason: %s", p)
	}
	// The second time the owner decides, with the paths named on the card.
	r.leadSays(specReply(specWithProtectedWork))
	r.advance()
	if flow.State(r.task.State) != flow.Spec {
		t.Fatalf("the spec did not reach the owner: %s", r.task.State)
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if c := rec.last(); !strings.Contains(c.Text, "Builder cannot change these protected paths: .github/workflows/ci.yml, .nightshift/project.yaml") {
		t.Fatalf("spec card: %s", c.Text)
	}
}

// Spec v7 of #1038 kept the protected change in a document for the owner: it passes at once.
func TestASpecThatLeavesTheProtectedChangeToTheOwnerPasses(t *testing.T) {
	r, _ := leadRig(t)
	r.advance()
	r.leadSays(specReply(strings.Replace(specWithProtectedWork, `"then":".github/workflows/ci.yml runs make verify, and .nightshift/project.yaml lists the go stack"`,
		`"then":"docs/protected-changes/skeleton.md holds the exact change to the protected .github/workflows/ci.yml, applied by the owner"`, 1)))
	r.advance()
	if r.countEvents("lead.rejected") != 0 || flow.State(r.task.State) != flow.Spec {
		t.Fatalf("%d rejections, state %s", r.countEvents("lead.rejected"), r.task.State)
	}
}

// A project file whose protected list does not compile still lets Lead run, with the built-in
// paths, so the owner can plan its fix (review of #551).
func TestABrokenProtectedListStillLetsLeadRun(t *testing.T) {
	r, _ := leadRig(t)
	r.commit(map[string]string{".nightshift/project.yaml": "name: app\nprotected: [\"/etc\"]\n"})
	r.advance()
	if p := string(r.leadJob().Payload); !strings.Contains(p, "Protected paths of this project: .nightshift/**") || strings.Contains(p, "/etc") {
		t.Fatalf("Lead's prompt: %s", p)
	}
	r.leadSays(specReply(specWithProtectedWork))
	r.advance()
	if r.countEvents("lead.rejected") != 1 {
		t.Fatalf("the check did not run on the built-in paths: %d rejections", r.countEvents("lead.rejected"))
	}
}
