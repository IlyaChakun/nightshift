package readapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/experience/readapi"
)

var update = flag.Bool("update", false, "rewrite the fixtures under ui/e2e/fixtures")

var token = strings.Repeat("ab", 24) // built, so no scanner takes it for a credential

var at = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

type fake struct{}

func (fake) Tenants(context.Context) ([]readapi.Tenant, error) {
	return []readapi.Tenant{{Name: "example-solo", Profile: "solo", Repos: []string{"github.com/example/app"}, Chat: "fake",
		Door: readapi.Door{Remote: true, ToolsOff: []string{}}, Review: readapi.Review{Mode: "off"}}}, nil
}

func (fake) Agents(context.Context) ([]readapi.Agent, error) {
	a := readapi.Agent{Name: "lead", Access: "worktree", Skills: []string{"own/grilling"}, Model: map[string]string{"claude": "claude-opus-5-5"}, Effort: "high", Prompt: "# Lead\nTurn an idea into a spec."}
	a.Limits.Minutes, a.Limits.Tokens = 20, 200000
	// A role without a pinned model: the screen must still say what runs.
	b := readapi.Agent{Name: "builder", Access: "worktree", Skills: []string{"own/write-docs"}, Model: map[string]string{}, Prompt: "# Builder\nWrite the code."}
	b.Limits.Minutes, b.Limits.Tokens = 45, 600000
	return []readapi.Agent{a, b}, nil
}

func (fake) Tasks(_ context.Context, tenant string, _ time.Time) ([]readapi.TaskItem, error) {
	if tenant != "example-solo" {
		return nil, readapi.ErrNotFound
	}
	return []readapi.TaskItem{{ID: 7, Title: "Add a health page", State: "building", Repo: "example/app", PR: 12, Updated: at}}, nil
}

func (fake) Task(_ context.Context, tenant string, id int64) (readapi.TaskDetail, error) {
	if tenant != "example-solo" || id != 7 {
		return readapi.TaskDetail{}, readapi.ErrNotFound
	}
	return readapi.TaskDetail{
		Task:     readapi.TaskItem{ID: 7, Title: "Add a health page", State: "building", Repo: "example/app", PR: 12, Updated: at},
		Outcome:  "It is released after merging, cause: merged.",
		PRURL:    "https://example.test/example/app/pull/12",
		Spec:     &readapi.SpecView{Title: "Health page", Goal: "A health page.", Criteria: []string{"Given the app runs, when /health is read, then it says ok."}},
		Totals:   readapi.Totals{Runs: 3, CostUSD: 1.25, Seconds: 540},
		Path:     []readapi.PathStep{{State: "grilling", At: at}, {State: "spec", At: at.Add(time.Hour)}, {State: "building", At: at.Add(2 * time.Hour)}},
		Timeline: []readapi.TimelineEntry{{At: at, Who: "owner", What: "idea: add a health page"}, {At: at.Add(time.Hour), Who: "lead", What: "spec ready", Full: "Goal: a health page."}},
	}, nil
}

func (fake) Instance(context.Context) (readapi.Instance, error) {
	last := at
	return readapi.Instance{Version: "v0.1.0", Tenants: []readapi.InstanceTenant{
		{Name: "example-solo", Waiting: 1, Running: 1, TasksCreated: 3, Jobs: 9, CostUSD: 4.5, EstimatedUSD: 4.5, LastActivity: &last},
		{Name: "example-team"},
	}}, nil
}

func (fake) Overview(_ context.Context, tenant string) (readapi.Overview, error) {
	if tenant != "example-solo" {
		return readapi.Overview{}, readapi.ErrNotFound
	}
	return readapi.Overview{
		Version: "v0.1.0",
		Waiting: []readapi.Waiting{{Task: readapi.TaskItem{ID: 8, Title: "Add search", State: "spec", Repo: "example/app", Updated: at}, Since: at, Text: "Spec: one task in `search.go`.\n*Add search*\n_I understood: find a task_title by words, see <https://example.com/a_b|the note>._ Not __init__.py.\n---\n• AC-1: a query finds a title", Where: "fake"}},
		Running: []readapi.Running{{Role: "builder", Task: "Add a health page", Since: at}},
		Day:     readapi.Day{TasksCreated: 3, TasksFinished: 2, Jobs: 9, Tokens: 120000, CostUSD: 4.5, EstimatedUSD: 4.5, LimitHits: 1},
		Lead:    readapi.Lead{Specs: 3, Clean: 2, Edits: 1, SentBack: 1},
		CI:      readapi.CI{Repos: []readapi.CIRepo{{Repo: "example/app", Runs: 40, Flaky: []string{}}}, Signals: []readapi.CISignal{}},
	}, nil
}

func (fake) Health(_ context.Context, tenant string) (readapi.Health, error) {
	if tenant != "example-solo" {
		return readapi.Health{}, readapi.ErrNotFound
	}
	return readapi.Health{Signals: []readapi.Signal{{Name: "Book", Recorded: true, Text: "reachable"}, {Name: "Code host: last contact"}}}, nil
}

func (fake) Memory(_ context.Context, tenant string) (readapi.Memory, error) {
	if tenant != "example-solo" {
		return readapi.Memory{}, readapi.ErrNotFound
	}
	n := readapi.Note{Title: "Tests run with make verify", Text: "A note an agent wrote.", At: at, Unverified: true}
	return readapi.Memory{Facts: []readapi.Fact{{Text: "The owner reads Russian.", Source: "owner"}}, Outcomes: []readapi.Note{}, Notes: []readapi.Note{n}, Lessons: []readapi.Note{}}, nil
}

func (fake) Search(_ context.Context, tenant, _ string) ([]readapi.Found, error) {
	if tenant != "example-solo" {
		return nil, readapi.ErrNotFound
	}
	return []readapi.Found{{Title: "Add a health page", Kind: "task_outcome", Quote: "Shipped.", At: at}}, nil
}

func (fake) Activity(_ context.Context, tenant string, _ readapi.ActivityQuery) (readapi.ActivityPage, error) {
	if tenant != "example-solo" {
		return readapi.ActivityPage{}, readapi.ErrNotFound
	}
	return readapi.ActivityPage{Events: []readapi.ActivityEvent{
		{At: at, Who: "lead", What: "spec ready", Task: &readapi.TaskRef{ID: 7, Title: "Add a health page"}},
		{At: at.Add(-30 * time.Minute), Who: "builder", What: "job 4 done", Task: &readapi.TaskRef{ID: 7, Title: "Add a health page"}},
		{At: at.Add(-time.Hour), Who: "owner", What: "idea: add a health page"},
	}}, nil
}

func (fake) Decisions(_ context.Context, tenant string, _ time.Time) (readapi.DecisionsView, error) {
	if tenant != "example-solo" {
		return readapi.DecisionsView{}, readapi.ErrNotFound
	}
	return readapi.DecisionsView{
		Decisions: []readapi.DecisionLine{{At: at, Task: readapi.TaskRef{ID: 7, Title: "Add a health page"}, Who: "owner", What: "approve", From: "spec", To: "queued", Link: "https://example.test/example/app/pull/12"}},
		Digest:    &readapi.DigestView{Text: "*Morning digest*\n---\n• Needs you (2)\n• Pull request https://example.test/example/app/pull/12 waits", At: at},
	}, nil
}

func (fake) ChatChannel(_ context.Context, tenant string) (readapi.ChatChannel, error) {
	if tenant != "example-solo" {
		return readapi.ChatChannel{}, readapi.ErrNotFound
	}
	return readapi.ChatChannel{Write: true, Threads: []readapi.ChatThread{
		{Task: readapi.TaskItem{ID: 7, Title: "Add a health page", State: "spec", Repo: "example/app", Updated: at}, Last: at.Add(time.Hour), Waiting: true},
		{Task: readapi.TaskItem{ID: 5, Title: "Fix the footer", State: "released", Repo: "example/app", Updated: at.Add(-time.Hour)}, Last: at.Add(-time.Hour)},
	}, Messages: []readapi.ChatEntry{{At: at, Who: "factory", Text: "*Morning digest*\n• Needs you (1)", Key: "c9"}}}, nil
}

func (fake) ChatThread(_ context.Context, tenant string, id int64, _ time.Time) (readapi.ChatThreadView, error) {
	if tenant != "example-solo" || id != 7 {
		return readapi.ChatThreadView{}, readapi.ErrNotFound
	}
	return readapi.ChatThreadView{
		Task: readapi.TaskItem{ID: 7, Title: "Add a health page", State: "spec", Repo: "example/app", Updated: at}, Open: true, Write: true,
		Entries: []readapi.ChatEntry{
			{At: at, Who: "owner", Text: "Add a health page", Source: "web", Key: "e1"},
			{At: at.Add(10 * time.Minute), Who: "lead", Text: "Should /health check the database?", Key: "c1", Card: &readapi.ChatCard{Kind: "question", Version: 1, Buttons: []readapi.ChatButton{}}},
			{At: at.Add(20 * time.Minute), Who: "owner", Text: "Yes, and say ok", Source: "chat", Key: "e2"},
			{At: at.Add(time.Hour), Who: "lead", Text: "Spec ready: a health page. See https://example.test/example/app/pull/12", Key: "c2", Card: &readapi.ChatCard{Kind: "spec_for_approval", Version: 2, Waiting: true,
				Buttons: []readapi.ChatButton{{Action: "approve", Label: "Approve"}, {Action: "edit", Label: "Edit"}, {Action: "reject", Label: "Reject"}}}},
		},
	}, nil
}

func (fake) Spend(_ context.Context, _ time.Time, days int, _ string) (readapi.Spend, error) {
	line := readapi.SpendLine{Name: "builder", CostUSD: 4.5, Tokens: 120000, Jobs: 9}
	return readapi.Spend{
		Days: days, Total: readapi.SpendLine{Name: "all", CostUSD: 4.5, Tokens: 120000, Jobs: 9},
		ByDay: []readapi.SpendLine{{Name: "2026-12-01", CostUSD: 4.5, Tokens: 120000, Jobs: 9}}, ByRole: []readapi.SpendLine{line},
		ByModel: []readapi.SpendLine{{Name: "claude-sonnet-5-5", CostUSD: 4.5, Tokens: 120000, Jobs: 9}}, ByTenant: []readapi.SpendLine{{Name: "example-solo", CostUSD: 4.5, Tokens: 120000, Jobs: 9}},
		ByProvider: []readapi.SpendProvider{{Name: "claude-sub", CostUSD: 4.5, Tokens: 120000, Jobs: 9, Subscription: true}},
		ByTask:     []readapi.SpendLine{{Name: "example-solo: Add a health page", CostUSD: 4.5, Tokens: 120000, Jobs: 9}},
		Shipped:    readapi.Shipped{Tasks: 2, MedianUSD: 2.25, LostTasks: 1, LostUSD: 0.5},
	}, nil
}

func (fake) Rules(context.Context) (readapi.Rules, error) {
	return readapi.Rules{Days: 30, Stacks: []readapi.RuleStack{{Stack: "go", Cards: []readapi.RuleCard{{ID: "go.style", Title: "Go follows style.md", Enforcement: "guidance", Severity: "warn", Findings: 3}}}}, Other: []readapi.RuleCount{{Rule: "ci.failed", Findings: 2}}}, nil
}

func (fake) Environments(_ context.Context, tenant string) (readapi.Environments, error) {
	if tenant != "example-solo" {
		return readapi.Environments{}, readapi.ErrNotFound
	}
	return readapi.Environments{Environments: []readapi.EnvironmentView{
		{Name: "local", Promote: "auto", Live: &readapi.Deployed{Revision: "4f2a9c1", Task: &readapi.TaskRef{ID: 7, Title: "Add CSV export"}, Since: at, PromotedBy: "auto"}, Before: "1b3d5e7", LastSmoke: &readapi.Smoke{Result: "passed", At: at}, Waiting: []readapi.Pending{}},
		{Name: "pilot", Promote: "button", Live: &readapi.Deployed{Revision: "1b3d5e7", Task: &readapi.TaskRef{ID: 5, Title: "Fix the login page"}, Since: at.Add(-48 * time.Hour), PromotedBy: "person"}, LastSmoke: &readapi.Smoke{Result: "passed", At: at.Add(-48 * time.Hour)}, Waiting: []readapi.Pending{{Revision: "4f2a9c1", Task: &readapi.TaskRef{ID: 7, Title: "Add CSV export"}, Since: at, State: "waiting"}}},
		{Name: "prod", Promote: "button", Production: true, Waiting: []readapi.Pending{}},
	}}, nil
}

func (fake) Tools(context.Context) (readapi.Tools, error) {
	return readapi.Tools{
		Tools: []readapi.Tool{{Name: "status", Kind: "read", Off: []string{}}, {Name: "approve", Kind: "decision", Off: []string{"example-solo"}}},
		Roles: []readapi.RoleReach{{Name: "lead", Repository: "worktree", Skills: []string{"own/grilling"}}},
	}, nil
}

func handler(t *testing.T) http.Handler {
	t.Helper()
	h, err := readapi.New(fake{}, token)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func do(h http.Handler, method, path, tok string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// concrete turns a route pattern into a path the fake answers.
func concrete(pattern string) string {
	_, path, _ := strings.Cut(pattern, " ")
	path = strings.NewReplacer("{tenant}", "example-solo", "{task}", "7").Replace(path)
	if strings.HasSuffix(path, "/search") {
		path += "?q=health"
	}
	return path
}

func TestShortTokenRefused(t *testing.T) {
	if _, err := readapi.New(fake{}, "short"); err == nil {
		t.Fatal("a short token was accepted")
	}
}

func TestEveryRouteNeedsTheToken(t *testing.T) {
	h := handler(t)
	for _, route := range readapi.Routes() {
		path := concrete(route)
		for _, tok := range []string{"", strings.Repeat("cd", 24)} {
			if got := do(h, "GET", path, tok).Code; got != http.StatusUnauthorized {
				t.Errorf("%s with token %q: %d, want 401", path, tok, got)
			}
		}
	}
}

func TestEveryOtherMethodIs405(t *testing.T) {
	h := handler(t)
	for _, route := range readapi.Routes() {
		path := concrete(route)
		for _, m := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE", "CONNECT"} {
			if got := do(h, m, path, token).Code; got != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: %d, want 405", m, path, got)
			}
		}
	}
}

func TestProblems(t *testing.T) {
	h := handler(t)
	for path, want := range map[string]int{
		"/api/v1/tenants/example-solo/tasks?days=0":           400,
		"/api/v1/tenants/example-solo/tasks?days=31":          400,
		"/api/v1/tenants/other/tasks":                         404,
		"/api/v1/tenants/example-solo/tasks/x":                400,
		"/api/v1/tenants/example-solo/tasks/8":                404,
		"/api/v1/tenants/example-solo/search":                 400,
		"/api/v1/tenants/example-solo/activity?group=x":       400,
		"/api/v1/tenants/example-solo/activity?before=-1":     400,
		"/api/v1/tenants/example-solo/decisions?days=99":      400,
		"/api/v1/spend?days=0":                                400,
		"/api/v1/tenants/example-solo/chat/7?after=yesterday": 400,
		"/api/v1/tenants/example-solo/chat/0":                 400,
		"/api/v1/tenants/example-solo/chat/8":                 404,
		"/api/v1/tenants/nobody/chat":                         404,
		"/api/v1/tenants/other/overview":                      404,
		"/api/v1/tenants/other/environments":                  404,
	} {
		w := do(h, "GET", path, token)
		if w.Code != want || w.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: %d %s, want %d problem+json", path, w.Code, w.Header().Get("Content-Type"), want)
		}
		checkSchema(t, "Problem", w.Body.Bytes())
	}
}

// contract is schemas/readapi.yaml as a JSON Schema resource: OpenAPI 3.1 schemas are JSON Schema.
func contract(t *testing.T) (doc map[string]any, c *jsonschema.Compiler) {
	t.Helper()
	raw, err := os.ReadFile("../../../schemas/readapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	j, _ := json.Marshal(doc)
	parsed, err := jsonschema.UnmarshalJSON(bytes.NewReader(j))
	if err != nil {
		t.Fatal(err)
	}
	c = jsonschema.NewCompiler()
	if err := c.AddResource("https://example.test/readapi", parsed); err != nil {
		t.Fatal(err)
	}
	return doc, c
}

func checkSchema(t *testing.T, name string, body []byte) {
	t.Helper()
	_, c := contract(t)
	sch, err := c.Compile("https://example.test/readapi#/components/schemas/" + name)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("%s: not JSON: %v", name, err)
	}
	if err := sch.Validate(inst); err != nil {
		t.Errorf("%s does not match the contract: %v\n%s", name, err, body)
	}
}

// TestRoutesMatchContract fails when the router and the contract's paths differ, either way.
func TestRoutesMatchContract(t *testing.T) {
	doc, _ := contract(t)
	var fromFile []string
	for p, ops := range doc["paths"].(map[string]any) {
		for m := range ops.(map[string]any) {
			fromFile = append(fromFile, strings.ToUpper(m)+" "+p)
		}
	}
	slices.Sort(fromFile)
	want := readapi.Routes()
	slices.Sort(want)
	if !slices.Equal(fromFile, want) {
		t.Fatalf("contract paths %v differ from routes %v", fromFile, want)
	}
}

// schemaOf names the response schema of each route.
var schemaOf = map[string]string{
	"/api/v1/tenants": "TenantList", "/api/v1/overview": "Instance", "/api/v1/agents": "AgentList", "/api/v1/flow": "Flow",
	"/api/v1/tenants/example-solo/tasks": "TaskList", "/api/v1/tenants/example-solo/tasks/7": "TaskDetail",
	"/api/v1/tenants/example-solo/overview": "Overview", "/api/v1/tenants/example-solo/health": "Health",
	"/api/v1/tenants/example-solo/memory": "Memory", "/api/v1/tenants/example-solo/search?q=health": "SearchResult",
	"/api/v1/tenants/example-solo/activity": "Activity", "/api/v1/tenants/example-solo/decisions": "Decisions", "/api/v1/spend": "Spend",
	"/api/v1/rules": "Rules", "/api/v1/tools": "Tools", "/api/v1/tenants/example-solo/environments": "Environments",
	"/api/v1/tenants/example-solo/chat": "ChatChannel", "/api/v1/tenants/example-solo/chat/7": "ChatThread",
}

// TestResponsesMatchContractAndFixtures validates every response against the contract and keeps
// the fixtures the UI's Playwright tests load identical to what the handlers return.
func TestResponsesMatchContractAndFixtures(t *testing.T) {
	h := handler(t)
	for path, name := range schemaOf {
		w := do(h, "GET", path, token)
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		checkSchema(t, name, w.Body.Bytes())
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, w.Body.Bytes(), "", "  "); err != nil {
			t.Fatal(err)
		}
		pretty.WriteByte('\n')
		file := filepath.Join("../../../ui/e2e/fixtures", strings.TrimPrefix(strings.NewReplacer("/", "_", "?q=", "_").Replace(path), "_api_v1_")+".json")
		if *update {
			if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, pretty.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(file) //nolint:gosec // a fixed fixture folder
		if err != nil || !bytes.Equal(got, pretty.Bytes()) {
			t.Errorf("fixture %s is missing or stale; run `go test ./internal/experience/readapi -update`", file)
		}
	}
}

// TestFlowHasEveryStateAndMove: the graph is derived from the machine, so every state and every
// move Next allows is in the reply.
func TestFlowHasEveryStateAndMove(t *testing.T) {
	var v struct {
		States []struct{ Name, Group string }
		Moves  []struct{ From, Event, To string }
	}
	if err := json.Unmarshal(do(handler(t), "GET", "/api/v1/flow", token).Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range v.States {
		names = append(names, s.Name)
	}
	for _, s := range flow.All() {
		if !slices.Contains(names, string(s)) {
			t.Errorf("state %s missing", s)
		}
	}
	if len(v.Moves) != len(flow.Edges()) {
		t.Errorf("%d moves, flow has %d", len(v.Moves), len(flow.Edges()))
	}
}
