package onboard_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/customization/onboard"
)

const draftTenant = `name: demo
governance: solo
data_classification: internal
repos: [github.com/example-owner/demo]
people: { owner: { chat: U0OWNER, github: example-owner }, approvers: [owner] }
chat: { adapter: inbox }
tracker: { adapter: none }
docs: { adapter: git, path: docs/ }
providers: { lead: [fake], builder: [fake], verifier: [fake] }
review: { mode: all }
schedule: { timezone: Etc/UTC }
`

// howWeWork is the template of the "how we work" interview with every question answered.
func howWeWork(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../templates/how-we-work.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "(ask)", "(answered)")
}

// projectDraft is the interview's project.yaml: it lists the instruction files every role reads.
const projectDraft = validProject + "instructions: [AGENTS.md, docs/how-we-work.md]\n"

func drafts(t *testing.T) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		"project.yaml":      file(projectDraft),
		"tenant.yaml":       file(draftTenant),
		"blast-radius.yaml": file(blastRules),
		"how-we-work.md":    file(howWeWork(t)),
	}
}

// An empty repository: the interview's drafts alone make it valid, and initialization adds
// what it lacks (regression: onboarding of a new tenant, 2026-11-29).
func TestInitializeAnEmptyRepository(t *testing.T) {
	t.Parallel()
	got, problems := onboard.Initialize(fstest.MapFS{}, drafts(t), config.NewValidator(), []string{"go"}, "demo")
	if onboard.HasErrors(problems) {
		t.Fatalf("problems: %v", problems)
	}
	for _, f := range []string{".nightshift/project.yaml", ".nightshift/blast-radius.yaml", "AGENTS.md", "LEARNINGS.md", onboard.HowWeWork} {
		if _, ok := got.Files[f]; !ok {
			t.Errorf("the pull request lacks %s", f)
		}
	}
	ci := string(got.Manual[".github/workflows/verify.yml"])
	if !strings.Contains(ci, "run: |\n          make verify") || !strings.Contains(ci, "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1") {
		t.Fatalf("CI draft:\n%s", ci)
	}
	if _, ok := got.Files[".github/workflows/verify.yml"]; ok {
		t.Fatal("the factory's App may not push a workflow")
	}
	if !strings.Contains(string(got.Tenant), "governance: solo") {
		t.Fatalf("tenant: %s", got.Tenant)
	}
}

func TestInitializeKeepsWhatTheRepositoryHas(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		"AGENTS.md": file("# x\n"), "LEARNINGS.md": file("# l\n"), ".github/workflows/ci.yml": file("x"), onboard.HowWeWork: file("# ours\n"),
		".nightshift/blast-radius.yaml": file(blastRules),
	}
	got, problems := onboard.Initialize(repo, drafts(t), config.NewValidator(), []string{"go"}, "demo")
	if onboard.HasErrors(problems) {
		t.Fatalf("problems: %v", problems)
	}
	if len(got.Files) != 1 || len(got.Manual) != 0 {
		t.Fatalf("files %v, manual %v: only project.yaml is new", keys(got.Files), keys(got.Manual))
	}
}

func TestInitializeRefusesInvalidDrafts(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		edit func(fstest.MapFS)
		want string
	}{
		"discovery draft only": {func(d fstest.MapFS) { d["project.yaml"] = file("name: demo\nstack: [go]\n") }, "project.yaml"},
		"no tenant draft":      {func(d fstest.MapFS) { delete(d, "tenant.yaml") }, "tenant.yaml"},
		"bad tenant":           {func(d fstest.MapFS) { d["tenant.yaml"] = file("name: demo\n") }, "tenant.yaml"},
		"no blast radius":      {func(d fstest.MapFS) { delete(d, "blast-radius.yaml") }, "blast-radius.yaml"},
		"wrong name":           {func(d fstest.MapFS) { d["project.yaml"] = file(strings.Replace(validProject, "demo", "other", 1)) }, "the tenant is \"demo\""},
		"missing instruction": {func(d fstest.MapFS) {
			d["project.yaml"] = file(validProject + "instructions: [NOPE.md, docs/how-we-work.md]\n")
		}, "NOPE.md"},
		"no how we work": {func(d fstest.MapFS) { delete(d, "how-we-work.md") }, "how we work"},
		"not listed":     {func(d fstest.MapFS) { d["project.yaml"] = file(validProject + "instructions: [AGENTS.md]\n") }, "list docs/how-we-work.md in `instructions`"},
		"a skipped topic": {func(d fstest.MapFS) {
			d["how-we-work.md"] = file(strings.Replace(howWeWork(t), "## Merging", "## Later", 1))
		}, `"## Merging"`},
		"an unanswered question": {func(d fstest.MapFS) {
			d["how-we-work.md"] = file(howWeWork(t) + "- Not wanted: (ask).\n")
		}, "not answered yet"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := drafts(t)
			tt.edit(d)
			_, problems := onboard.Initialize(fstest.MapFS{}, d, config.NewValidator(), []string{"go"}, "demo")
			text := ""
			for _, p := range problems {
				text += p.String() + "\n"
			}
			if !onboard.HasErrors(problems) || !strings.Contains(text, tt.want) {
				t.Fatalf("problems %q, want an error naming %q", text, tt.want)
			}
		})
	}
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestPRBodyCarriesTheHandCommittedWorkflow(t *testing.T) {
	t.Parallel()
	got, _ := onboard.Initialize(fstest.MapFS{}, drafts(t), config.NewValidator(), []string{"go"}, "demo")
	body := onboard.PRBody(got)
	if !strings.Contains(body, "Add `.github/workflows/verify.yml` yourself") || !strings.Contains(body, "make verify") || !strings.Contains(body, "- `AGENTS.md`") {
		t.Fatalf("body:\n%s", body)
	}
	if steps := onboard.NextSteps(got, "demo"); !strings.Contains(steps, "commit .github/workflows/verify.yml") {
		t.Fatalf("next steps:\n%s", steps)
	}
}

// Review of #509: a verify command with a colon, a hash or a quote broke the CI draft's YAML,
// and `instructions: [AGENTS.md]` in an empty repository got no AGENTS.md draft.
func TestInitializeCIDraftKeepsAnyCommandAndDraftsANamedAgentsMD(t *testing.T) {
	t.Parallel()
	for _, verify := range []string{"go test ./... && echo 'status: ok'", `"./verify.sh" --all`, "make verify # all", "*.sh"} {
		d := drafts(t)
		d["project.yaml"] = file(strings.Replace(validProject, "verify: make verify", "verify: '"+strings.ReplaceAll(verify, "'", "''")+"'", 1) + "instructions: [AGENTS.md, docs/how-we-work.md]\n")
		got, problems := onboard.Initialize(fstest.MapFS{}, d, config.NewValidator(), []string{"go"}, "demo")
		if onboard.HasErrors(problems) {
			t.Fatalf("%q: %v", verify, problems)
		}
		var wf struct {
			Jobs map[string]struct {
				Steps []struct {
					Run string `yaml:"run"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(got.Manual[".github/workflows/verify.yml"], &wf); err != nil {
			t.Fatalf("%q: %v", verify, err)
		}
		steps := wf.Jobs["verify"].Steps
		if last := steps[len(steps)-1].Run; strings.TrimSpace(last) != verify {
			t.Fatalf("run = %q, want %q", last, verify)
		}
		if _, ok := got.Files["AGENTS.md"]; !ok {
			t.Fatal("instructions name AGENTS.md and the repository has none: it must be drafted")
		}
	}
}

func TestAnEmptyWorkflowsDirectoryIsNoCI(t *testing.T) {
	t.Parallel()
	if onboard.HasCI(fstest.MapFS{".github/workflows/.keep": file("")}) || !onboard.HasCI(fstest.MapFS{".github/workflows/ci.yml": file("x")}) {
		t.Fatal("HasCI")
	}
}

// The template as it ships leaves the owner's questions open, so an interview that skipped
// them cannot reach the pull request.
func TestTheBareTemplateIsNotAnAnswer(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../templates/how-we-work.md")
	if err != nil {
		t.Fatal(err)
	}
	d := drafts(t)
	d["how-we-work.md"] = file(string(raw))
	_, problems := onboard.Initialize(fstest.MapFS{}, d, config.NewValidator(), []string{"go"}, "demo")
	if !onboard.HasErrors(problems) {
		t.Fatal("the unanswered template was accepted")
	}
}

// Review of #525: answers for a repository that already has the file are not dropped silently,
// and a tenant onboarded before the interview had this part is not blocked.
func TestInitializeKeepsTheRepositorysHowWeWork(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{onboard.HowWeWork: file("# ours\n"), "AGENTS.md": file("# x\n")}
	got, problems := onboard.Initialize(repo, drafts(t), config.NewValidator(), []string{"go"}, "demo")
	if onboard.HasErrors(problems) || got.Files[onboard.HowWeWork] != nil {
		t.Fatalf("problems %v, files %v", problems, keys(got.Files))
	}
	if !slices.ContainsFunc(problems, func(p onboard.Problem) bool { return p.Warning && strings.Contains(p.Message, "is kept") }) {
		t.Fatalf("no warning that the draft is not used: %v", problems)
	}
	onboarded := fstest.MapFS{".nightshift/project.yaml": file(validProject), "AGENTS.md": file("# x\n"), ".nightshift/blast-radius.yaml": file(blastRules)}
	d := drafts(t)
	delete(d, "how-we-work.md")
	d["project.yaml"] = file(validProject)
	if _, problems := onboard.Initialize(onboarded, d, config.NewValidator(), []string{"go"}, "demo"); onboard.HasErrors(problems) {
		t.Fatalf("an onboarded tenant without the file was blocked: %v", problems)
	}
}

// Review of #525: a real answer that contains "(ask" is not taken for an open question.
func TestAnAnswerMayMentionAsking(t *testing.T) {
	t.Parallel()
	d := drafts(t)
	d["how-we-work.md"] = file(howWeWork(t) + "- Deploys: (ask me first), (asked on 2026-11-29).\n")
	if _, problems := onboard.Initialize(fstest.MapFS{}, d, config.NewValidator(), []string{"go"}, "demo"); onboard.HasErrors(problems) {
		t.Fatalf("problems: %v", problems)
	}
}

// Review of #525: a project whose own CLAUDE.md the CLI discovered must keep it in the list
// when docs/how-we-work.md joins it, or the roles stop reading it.
func TestHowWeWorkAloneDoesNotHideTheProjectsInstructions(t *testing.T) {
	t.Parallel()
	d := drafts(t)
	d["project.yaml"] = file(validProject + "instructions: [docs/how-we-work.md]\n")
	_, problems := onboard.Initialize(fstest.MapFS{"CLAUDE.md": file("# ours\n")}, d, config.NewValidator(), []string{"go"}, "demo")
	if !onboard.HasErrors(problems) || !slices.ContainsFunc(problems, func(p onboard.Problem) bool { return strings.Contains(p.Message, "names only") }) {
		t.Fatalf("problems: %v", problems)
	}
}

// The AGENTS.md draft has the sections the all.agents-md card asks for (standards/industry/all/).
func TestAgentsDraftHasTheIndexSections(t *testing.T) {
	t.Parallel()
	got, problems := onboard.Initialize(fstest.MapFS{}, drafts(t), config.NewValidator(), []string{"go"}, "demo")
	if onboard.HasErrors(problems) {
		t.Fatal(problems)
	}
	draft := string(got.Files["AGENTS.md"])
	for _, h := range []string{"## What this is", "## Commands", "## Layout", "## Documents", "## Rules", "docs/how-we-work.md", "make verify"} {
		if !strings.Contains(draft, h) {
			t.Errorf("the AGENTS.md draft lacks %q:\n%s", h, draft)
		}
	}
}
