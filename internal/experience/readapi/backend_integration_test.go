package readapi_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/experience/readapi"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// roleLogin serializes ALTER ROLE: a role belongs to the cluster, which parallel tests share.
var roleLogin sync.Mutex

func readOnlyPool(t *testing.T, db *pgtest.DB) *pgxpool.Pool {
	t.Helper()
	roleLogin.Lock()
	_, err := db.Owner.ExecContext(t.Context(), `ALTER ROLE readapi_ro LOGIN PASSWORD 'test-only'`)
	roleLogin.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	return db.Pool(t, "readapi_ro")
}

// T3: tasks and the timeline come from the book through the SELECT-only role; a planted secret is
// masked, a person's id is not shown, another tenant's task is a 404, and the role cannot write.
func TestBookReadsTasksAndTimelineAsReadOnlyRole(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	ro := readOnlyPool(t, db)
	q := bookdb.New(svc)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add a page"})
	if err != nil {
		t.Fatal(err)
	}
	leak := "sk-ant-" + strings.Repeat("x", 30)
	if _, err := svc.Exec(ctx, `INSERT INTO book.events (tenant, task_id, kind, actor, payload) VALUES
		('example-solo', $1, 'task.moved', 'U0PERSON1', '{"from":"idea","to":"grilling","event":"lead_started"}'),
		('example-solo', $1, 'lead.question', 'lead', jsonb_build_object('text', $2::text)),
		('example-solo', $1, 'lead.spec', 'lead', '{"title":"Page","goal":"A page.","acceptance_criteria":[{"id":"AC1","given":"the app runs","when":"it is opened","then":"it shows"}]}')`, task.ID, "key "+leak); err != nil {
		t.Fatal(err)
	}
	b := &readapi.Book{Pool: ro, Config: map[string]config.Tenant{"example-solo": {Name: "example-solo"}, "example-team": {Name: "example-team"}}, Roles: os.DirFS("../../../roles"), Mask: mask.NewMasker()}

	tasks, err := b.Tasks(ctx, "example-solo", task.CreatedAt.Time.AddDate(0, 0, -1))
	if err != nil || len(tasks) != 1 || tasks[0].Title != "Add a page" {
		t.Fatalf("tasks %+v, err %v", tasks, err)
	}
	d, err := b.Task(ctx, "example-solo", task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Path) != 1 || d.Path[0].State != "grilling" {
		t.Errorf("path %+v", d.Path)
	}
	var all strings.Builder
	for _, e := range d.Timeline {
		all.WriteString(e.Who + " " + e.What + " " + e.Full + "\n")
	}
	if strings.Contains(all.String(), leak) || strings.Contains(all.String(), "U0PERSON1") || !strings.Contains(all.String(), "key") {
		t.Errorf("the timeline shows a secret or a person's id:\n%s", all.String())
	}
	if d.Spec == nil || d.Spec.Goal != "A page." || len(d.Spec.Criteria) != 1 || d.Totals.Runs != 0 {
		t.Errorf("spec %+v totals %+v", d.Spec, d.Totals)
	}
	if _, err := b.Task(ctx, "example-team", task.ID); err == nil {
		t.Error("another tenant read the task")
	}
	if _, err := b.Tasks(ctx, "nobody", task.CreatedAt.Time); err == nil {
		t.Error("an unknown tenant was listed")
	}
	if _, err := ro.Exec(ctx, `UPDATE book.tasks SET title = 'x'`); err == nil {
		t.Error("the read role changed a task")
	}
	if _, err := ro.Exec(ctx, `SELECT * FROM book.settings`); err == nil {
		t.Error("the read role read a table it has no grant on")
	}
}

// The agents come from the role files of the image, prompt included.
func TestBookAgentsHaveTheirPrompts(t *testing.T) {
	t.Parallel()
	b := &readapi.Book{Roles: os.DirFS("../../../roles"), Mask: mask.NewMasker()}
	agents, err := b.Agents(t.Context())
	if err != nil || len(agents) < 3 {
		t.Fatalf("agents %v, err %v", len(agents), err)
	}
	for _, a := range agents {
		if a.Name == "lead" && !strings.Contains(a.Prompt, "Lead") {
			t.Errorf("lead has no prompt: %q", a.Prompt)
		}
	}
}

// seedOverview writes what the overview test reads and returns the secret planted in a card.
func seedOverview(t *testing.T, svc *pgxpool.Pool) (leak string) {
	t.Helper()
	ctx := t.Context()
	q := bookdb.New(svc)
	spec, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add search"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exec(ctx, `UPDATE book.tasks SET state = 'spec' WHERE id = $1`, spec.ID); err != nil {
		t.Fatal(err)
	}
	leak = "sk-ant-" + strings.Repeat("y", 30)
	for _, ins := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO book.events (tenant, task_id, kind, actor, payload) VALUES ('example-solo', $1, 'lead.spec', 'lead', jsonb_build_object('text', $2::text))`, []any{spec.ID, "Goal: search " + leak}},
		{`INSERT INTO book.documents (tenant, kind, title, body, status) VALUES
			('example-solo', 'task_outcome', 'Health page outcome', 'Shipped the health page', 'active'),
			('example-solo', 'note', 'Note of builder: use make verify', 'An agent note', 'proposed'),
			('example-solo', 'learning', 'Own lesson', 'Lesson text', 'active'),
			('_factory', 'learning', 'Factory lesson', 'Shared lesson', 'active'),
			('example-team', 'task_outcome', 'Health page outcome of another tenant', 'Secret of team', 'active')`, nil},
	} {
		if _, err := svc.Exec(ctx, ins.sql, ins.args...); err != nil {
			t.Fatal(err)
		}
	}
	other, _ := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Run job"})
	job, err := q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: "example-solo", TaskID: other.ID, Role: "builder", Provider: "claude-sub", Payload: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exec(ctx, `UPDATE book.jobs SET state = 'running', started_at = now(), token_sha256 = repeat('ab', 32), lease_until = now() + interval '5 minutes' WHERE id = $1`, job.ID); err != nil {
		t.Fatal(err)
	}
	return leak
}

// T3: overview, health, memory and search as the read-only role: a waiting card with its text, a
// running job, "not recorded" for what the book does not hold, unverified notes marked, the
// factory's lessons shared and another tenant's documents not, secrets masked.
func TestBookOverviewHealthMemoryAndSearch(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	ro := readOnlyPool(t, db)
	leak := seedOverview(t, svc)
	b := &readapi.Book{Pool: ro, Version: "v0.1.0", Roles: os.DirFS("../../../roles"), Mask: mask.NewMasker(),
		Config: map[string]config.Tenant{"example-solo": {Name: "example-solo"}, "example-team": {Name: "example-team"}}}

	o, err := b.Overview(ctx, "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Waiting) != 1 || o.Waiting[0].Task.Title != "Add search" || !strings.Contains(o.Waiting[0].Text, "Goal: search") || strings.Contains(o.Waiting[0].Text, leak) {
		t.Errorf("waiting %+v", o.Waiting)
	}
	if len(o.Running) != 1 || o.Running[0].Role != "builder" || o.Version != "v0.1.0" {
		t.Errorf("running %+v, version %q", o.Running, o.Version)
	}
	in, err := b.Instance(ctx)
	if err != nil || len(in.Tenants) != 2 || in.Tenants[0].Name != "example-solo" || in.Tenants[0].Waiting != 1 || in.Tenants[0].Running != 1 || in.Tenants[1].Running != 0 || in.Tenants[1].LastActivity != nil {
		t.Errorf("instance %+v, err %v", in, err)
	}
	h, err := b.Health(ctx, "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]bool{}
	for _, s := range h.Signals {
		recorded[s.Name] = s.Recorded
	}
	if !recorded["Book"] || !recorded["This tenant: last job started or finished"] || !recorded["Worker (shared by all tenants): last job started or finished"] || recorded["Code host: last contact"] || recorded["Digest: last sent"] {
		t.Errorf("signals %+v", h.Signals)
	}
	m, err := b.Memory(ctx, "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Outcomes) != 1 || len(m.Notes) != 1 || !m.Notes[0].Unverified || m.Outcomes[0].Unverified || len(m.Lessons) != 2 {
		t.Errorf("memory %+v", m)
	}
	hits, err := b.Search(ctx, "example-solo", "health")
	if err != nil || len(hits) == 0 {
		t.Fatalf("hits %+v, err %v", hits, err)
	}
	for _, hit := range hits {
		if strings.Contains(hit.Title+hit.Quote, "another tenant") || strings.Contains(hit.Quote, "Secret of team") {
			t.Errorf("another tenant's document: %+v", hit)
		}
	}
	unknownTenantRefused(t, b)
}

// Live round of 2026-12-09: an escalated task's card on the Overview showed Builder's handoff as
// "handoff decisions: [...] done: [...] pending: [...]". It says why the task stopped and what the
// owner decides, as the task page does, with no payload.
func TestTheOverviewSaysWhyAnEscalatedTaskStopped(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	task, err := bookdb.New(svc).CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add export"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exec(ctx, `UPDATE book.tasks SET state = 'escalated' WHERE id = $1`, task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exec(ctx, `INSERT INTO book.events (tenant, task_id, kind, actor, payload) VALUES
		('example-solo', $1, 'task.moved', 'system', '{"from":"building","to":"escalated","event":"budget_exhausted"}'),
		('example-solo', $1, 'handoff', 'builder', '{"decisions":["use csv"],"done":["export"],"pending":["tests"]}')`, task.ID); err != nil {
		t.Fatal(err)
	}
	b := &readapi.Book{Pool: readOnlyPool(t, db), Mask: mask.NewMasker(), Config: map[string]config.Tenant{"example-solo": {Name: "example-solo"}}}
	o, err := b.Overview(ctx, "example-solo")
	if err != nil || len(o.Waiting) != 1 {
		t.Fatalf("waiting %+v (%v)", o.Waiting, err)
	}
	text := o.Waiting[0].Text
	if strings.Contains(text, "[") || strings.Contains(text, "decisions") || !strings.Contains(text, "escalated after building, cause: budget exhausted") || !strings.Contains(text, "cancel") {
		t.Errorf("the card reads %q", text)
	}
}

// Live round of 2026-12-09: a spec card on the Overview showed the whole `lead.spec` payload and
// a review its handoff arrays. The card says what the owner was asked in the chat, else the task's
// status line (an approved spec card of the same task is not the question); with no card, the newest words about the task, never a payload.
func TestTheOverviewShowsWhatTheOwnerWasAsked(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(svc)
	spec, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add export"})
	if err != nil {
		t.Fatal(err)
	}
	review, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add import"})
	if err != nil {
		t.Fatal(err)
	}
	status, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add a filter"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exec(ctx, `WITH moved AS (UPDATE book.tasks SET state = 'human_review' WHERE id = $1 RETURNING id), said AS (
			INSERT INTO book.events (tenant, task_id, kind, actor, payload)
			SELECT 'example-solo', id, 'handoff', 'builder', '{"done":["filter"],"pending":[]}'::jsonb FROM moved)
		INSERT INTO book.outbox (tenant, task_id, target, payload, idempotency_key, status)
		SELECT 'example-solo', id, 'chat', c.payload::jsonb, c.key || id::text, 'sent' FROM moved, (VALUES
			('{"kind":"spec_for_approval","version":1,"text":"Spec: a filter.","buttons":[{"action":"approve","label":"Approve"}]}', 'ask-'),
			('{"kind":"blocker_or_summary","version":1,"slot":"status","text":"Waits for your review of pull request 7"}', 'st-')) AS c(payload, key)`, status.ID); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`UPDATE book.tasks SET state = CASE WHEN id = $1::bigint THEN 'spec' ELSE 'human_review' END, pr_number = CASE WHEN id = $2::bigint THEN 9 END WHERE id IN ($1::bigint, $2::bigint)`,
		`INSERT INTO book.events (tenant, task_id, kind, actor, payload) VALUES
			('example-solo', $1::bigint, 'lead.spec', 'lead', '{"spec":{"goal":"export","tasks":[{"title":"csv"}]},"merge":"owner"}'),
			('example-solo', $2::bigint, 'task_created', 'cli:U0PERSON1', '{"text":"Import the old data","source":"cli"}'),
			('example-solo', $2::bigint, 'handoff', 'builder', '{"decisions":["one pass"],"done":["import"],"pending":[]}')`,
		`INSERT INTO book.outbox (tenant, task_id, target, payload, idempotency_key, status) VALUES
			('example-solo', $1::bigint, 'chat', '{"kind":"spec_for_approval","version":1,"text":"Spec: export the report as CSV. One task.","buttons":[{"action":"approve","label":"Approve"}]}', 'ask-' || $1::bigint::text, 'sent'),
			('example-solo', $1::bigint, 'chat', '{"kind":"blocker_or_summary","version":1,"slot":"status","text":"Status: spec"}', 'st-' || $2::bigint::text, 'sent')`,
	} {
		if _, err := svc.Exec(ctx, stmt, spec.ID, review.ID); err != nil {
			t.Fatal(err)
		}
	}
	b := &readapi.Book{Pool: readOnlyPool(t, db), Mask: mask.NewMasker(), Config: map[string]config.Tenant{"example-solo": {Name: "example-solo"}}}
	o, err := b.Overview(ctx, "example-solo")
	if err != nil || len(o.Waiting) != 3 {
		t.Fatalf("waiting %+v (%v)", o.Waiting, err)
	}
	for _, w := range o.Waiting {
		want := map[int64]string{spec.ID: "Spec: export the report as CSV. One task.", review.ID: "Pull request #9 passed the checks and Verifier. It waits for your review on the code host.", status.ID: "Waits for your review of pull request 7"}[w.Task.ID]
		if w.Text != want {
			t.Errorf("the card of %s reads %q, want %q", w.Task.Title, w.Text, want)
		}
	}
}

func unknownTenantRefused(t *testing.T, b *readapi.Book) {
	t.Helper()
	ctx := t.Context()
	for _, f := range []func() error{
		func() error { _, err := b.Overview(ctx, "nobody"); return err },
		func() error { _, err := b.Health(ctx, "nobody"); return err },
		func() error { _, err := b.Memory(ctx, "nobody"); return err },
		func() error { _, err := b.Search(ctx, "nobody", "x"); return err },
	} {
		if f() == nil {
			t.Error("an unknown tenant was read")
		}
	}
}

type activityEnv struct {
	b      *readapi.Book
	svc    *pgxpool.Pool
	q      *bookdb.Queries
	taskID int64
	leak   string
}

func (e activityEnv) add(t *testing.T, n int, kind string) {
	t.Helper()
	for i := range n {
		if _, err := e.svc.Exec(t.Context(), `INSERT INTO book.events (tenant, task_id, kind, actor, payload) VALUES ('example-solo', $1, $2, 'U0PERSON1', jsonb_build_object('text', $3::text))`,
			e.taskID, kind, fmt.Sprintf("message %d %s", i, e.leak)); err != nil {
			t.Fatal(err)
		}
	}
}

// pageAll reads the log page by page, adding 7 events after the first page, and returns how many it saw.
func (e activityEnv) pageAll(t *testing.T) int {
	t.Helper()
	total, before := 0, int64(0)
	for page := 0; ; page++ {
		p, err := e.b.Activity(t.Context(), "example-solo", readapi.ActivityQuery{Before: before})
		if err != nil {
			t.Fatal(err)
		}
		if page == 0 {
			e.add(t, 7, "owner_message") // arrives while the reader pages: must not shift the next pages
		}
		for _, ev := range p.Events {
			total++
			if strings.Contains(ev.What+ev.Who, e.leak) || strings.Contains(ev.Who, "U0PERSON1") {
				t.Fatalf("a secret or a person's id on the activity log: %+v", ev)
			}
			if ev.Task == nil || ev.Task.Title != "Add a page" {
				t.Fatalf("task not named: %+v", ev)
			}
		}
		if p.Last == 0 || !p.More {
			return total
		}
		before = p.Last
	}
}

func (e activityEnv) checkSpend(t *testing.T, ro *pgxpool.Pool) {
	t.Helper()
	ctx := t.Context()
	job, err := e.q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: "example-solo", TaskID: e.taskID, Role: "builder", Provider: "claude-sub", Payload: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Exec(ctx, `UPDATE book.jobs SET state = 'done', finished_at = now(), exit_reason = 'done',
		usage = '{"input_tokens": 1000, "output_tokens": 500, "cost_usd": 1.25, "model": "claude-sonnet-5-5"}' WHERE id = $1`, job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Exec(ctx, `UPDATE book.tasks SET state = 'canceled', pr_number = 12 WHERE id = $1`, e.taskID); err != nil {
		t.Fatal(err)
	}
	since := time.Now().Add(-time.Hour)
	s, err := e.b.Spend(ctx, since, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.ByProvider) != 1 || s.ByProvider[0].Name != "claude-sub" || !s.ByProvider[0].Subscription || s.ByProvider[0].CostUSD != 1.25 {
		t.Errorf("by provider %+v", s.ByProvider)
	}
	if one, err := e.b.Spend(ctx, since, 1, "example-solo"); err != nil || one.Tenant != "example-solo" || one.Total.Jobs != 1 {
		t.Errorf("one tenant: %+v, err %v", one, err)
	}
	if _, err := e.b.Spend(ctx, since, 1, "nobody"); err == nil {
		t.Error("an unknown tenant was summed")
	}
	if o, err := e.b.Overview(ctx, "example-solo"); err != nil || o.Day.EstimatedUSD != 1.25 {
		t.Errorf("overview estimate %+v, err %v", o.Day, err)
	}
	c, err := summary.Count(ctx, ro, "example-solo", since)
	if err != nil {
		t.Fatal(err)
	}
	if s.Total.CostUSD != c.CostUSD || s.Total.Tokens != c.Tokens || s.Total.Jobs != c.Jobs || s.Total.Jobs != 1 {
		t.Errorf("spend %+v differs from counters %+v", s.Total, c)
	}
	if len(s.ByModel) != 1 || s.ByModel[0].Name != "claude-sonnet-5-5" || len(s.ByRole) != 1 || len(s.ByTask) != 1 || s.Shipped.LostTasks != 1 || s.Shipped.LostUSD != 1.25 {
		t.Errorf("spend %+v", s)
	}
}

func (e activityEnv) checkDecision(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	if _, err := e.svc.Exec(ctx, `INSERT INTO book.events (tenant, task_id, kind, actor, payload) VALUES
		('example-solo', $1, 'task.moved', 'U0PERSON1', '{"from":"spec","to":"queued","event":"approve"}')`, e.taskID); err != nil {
		t.Fatal(err)
	}
	d, err := e.b.Decisions(ctx, "example-solo", time.Now().Add(-time.Hour))
	if err != nil || len(d.Decisions) != 1 {
		t.Fatalf("decisions %+v, err %v", d, err)
	}
	if got := d.Decisions[0]; got.Who != "owner" || got.What != "approve" || got.Link != "https://example.test/example/app/pull/12" {
		t.Errorf("decision %+v", got)
	}
	if d.Digest != nil {
		t.Errorf("a digest without one queued: %+v", d.Digest)
	}
}

// T3: the activity log pages newest first by id without gaps or repeats while new events arrive,
// filters by task and group, and masks a planted secret; spend totals match the counters; a
// decision links to its pull request and the last digest comes back.
func TestBookActivityDecisionsAndSpend(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ro := readOnlyPool(t, db)
	q := bookdb.New(svc)
	task, err := q.CreateTask(t.Context(), bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add a page"})
	if err != nil {
		t.Fatal(err)
	}
	e := activityEnv{svc: svc, q: q, taskID: task.ID, leak: "sk-ant-" + strings.Repeat("z", 30),
		b: &readapi.Book{Pool: ro, CodeHostURL: "https://example.test", Roles: os.DirFS("../../../roles"), Mask: mask.NewMasker(),
			Subscription: map[string]bool{"claude-sub": true}, Config: map[string]config.Tenant{"example-solo": {Name: "example-solo"}}}}
	e.add(t, 120, "owner_message")
	e.add(t, 5, "job.stage")
	e.add(t, 120, "worker.turn.started") // the newest rows are worker steps: dropped, but paging must go on past them
	// 125 events existed when the first page was read; the 7 later ones are newer than its first id.
	if total := e.pageAll(t); total != 125 {
		t.Errorf("paged %d events, want exactly the 125 that existed (no gap, no repeat)", total)
	}
	if g, err := e.b.Activity(t.Context(), "example-solo", readapi.ActivityQuery{Group: "jobs"}); err != nil || len(g.Events) != 5 {
		t.Errorf("group jobs: %d events, err %v", len(g.Events), err)
	}
	if g, err := e.b.Activity(t.Context(), "example-solo", readapi.ActivityQuery{Task: task.ID + 1000}); err != nil || len(g.Events) != 0 {
		t.Errorf("another task: %d events, err %v", len(g.Events), err)
	}
	e.checkSpend(t, ro)
	e.checkDecision(t)
}

// T3: rules count the findings of each card in 30 days, rules without a card are listed apart, the
// tools say read or decision and which tenant switched one off, and each role says what it reaches.
func TestBookRulesAndTools(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	ro := readOnlyPool(t, db)
	task, err := bookdb.New(svc).CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{"go.style", "go.style", "ci.failed"} {
		if _, err := svc.Exec(ctx, `INSERT INTO book.findings (tenant, task_id, rule_id, category, severity, layer_caught, message) VALUES ('example-solo', $1, $2, 'style', 'warn', 'L1', 'm')`, task.ID, rule); err != nil {
			t.Fatal(err)
		}
	}
	solo := config.Tenant{Name: "example-solo"}
	solo.MCP.ToolsOff = []string{"approve"}
	b := &readapi.Book{Pool: ro, Roles: os.DirFS("../../../roles"), Standards: os.DirFS("../../../standards"), Mask: mask.NewMasker(),
		Config: map[string]config.Tenant{"example-solo": solo}}
	r, err := b.Rules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var style *readapi.RuleCard
	for i, s := range r.Stacks {
		for j, c := range s.Cards {
			if c.ID == "go.style" {
				style = &r.Stacks[i].Cards[j]
			}
		}
	}
	if style == nil || style.Findings != 2 || len(r.Other) != 1 || r.Other[0].Rule != "ci.failed" || r.Other[0].Findings != 1 {
		t.Errorf("rules %+v", r)
	}
	tl, err := b.Tools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{}
	for _, tool := range tl.Tools {
		kinds[tool.Name] = tool.Kind
		if (tool.Name == "approve") != (len(tool.Off) == 1) {
			t.Errorf("tool %+v: off for the wrong tenants", tool)
		}
	}
	if kinds["status"] != "read" || kinds["approve"] != "decision" || len(tl.Tools) != 16 || len(tl.Roles) < 3 {
		t.Errorf("tools %+v", tl)
	}
}

// T3: what runs where comes from the book through the SELECT-only role and its views: after a
// rollback the revision that held runs, a person's promotion shows as "person" with no id, the
// platform output is not read, a waiting revision is shown, and the tables themselves stay closed
// to the role (plan item E5).
func TestBookReadsEnvironmentsThroughViews(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	ro := readOnlyPool(t, db)
	q := bookdb.New(svc)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add CSV export"})
	if err != nil {
		t.Fatal(err)
	}
	a, b2, c := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	if _, err := svc.Exec(ctx, `INSERT INTO book.deployments (tenant, environment, task_id, revision, previous, decision, result, detail, started_at) VALUES
		('example-solo', 'local', $1, $2, NULL, 'auto', 'released', '', now()),
		('example-solo', 'pilot', $1, $2, NULL, 'button:U0PERSON1', 'released', '', now()),
		('example-solo', 'local', $1, $3, $2, 'auto', 'released', '', now()),
		('example-solo', 'pilot', $1, $3, $2, 'button:U0PERSON1', 'rolled_back', 'token sk-ant-leak', now())`, task.ID, a, b2); err != nil {
		t.Fatal(err)
	}
	api, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/api", Title: "Add a health route"})
	if err != nil {
		t.Fatal(err)
	}
	carried, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Add an icon"})
	if err != nil {
		t.Fatal(err)
	}
	back, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/web", Title: "Rolled back"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exec(ctx, `UPDATE book.tasks SET state = CASE WHEN id = $1 THEN 'rolled_back' ELSE 'released' END WHERE id IN ($1, $2, $3, $4)`, back.ID, task.ID, api.ID, carried.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exec(ctx, `INSERT INTO book.promotions (tenant, environment, task_id, revision, state, includes) VALUES
		('example-solo', 'prod', $1, $2, 'waiting', ARRAY[$5::bigint]), ('example-solo', 'prod', $3, $4, 'held', '{}'),
		('example-solo', 'pilot', $5, $6, 'superseded', '{}'), ('example-solo', 'pilot', $7, $6, 'waiting', '{}')`,
		task.ID, c, api.ID, strings.Repeat("d", 40), carried.ID, strings.Repeat("e", 40), back.ID); err != nil {
		t.Fatal(err)
	}
	tenant := config.Tenant{Name: "example-solo", Environments: []config.Environment{{Name: "local", Promote: "auto"}, {Name: "pilot", Promote: "button"}, {Name: "prod", Promote: "button", Production: true}}}
	b := &readapi.Book{Pool: ro, Config: map[string]config.Tenant{"example-solo": tenant}, Mask: mask.NewMasker()}
	got, err := b.Environments(ctx, "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Environments) != 3 {
		t.Fatalf("environments %+v", got.Environments)
	}
	local, pilot, prod := got.Environments[0], got.Environments[1], got.Environments[2]
	if local.Name != "local" || local.Live == nil || local.Live.Revision != "bbbbbbb" || local.Before != "aaaaaaa" || local.Live.PromotedBy != "auto" || local.Live.Task == nil || local.Live.Task.Title != "Add CSV export" {
		t.Errorf("local %+v live %+v", local, local.Live)
	}
	if pilot.Live == nil || pilot.Live.Revision != "aaaaaaa" || pilot.Live.PromotedBy != "person" || pilot.LastSmoke == nil || pilot.LastSmoke.Result != "rolled_back" {
		t.Errorf("after the rollback pilot shows %+v live %+v smoke %+v", pilot, pilot.Live, pilot.LastSmoke)
	}
	// Two repositories of the tenant each have a revision before prod: both show, with their state.
	if prod.Live != nil || !prod.Production || len(prod.Waiting) != 2 || prod.Waiting[0].Revision != "ccccccc" || prod.Waiting[1].State != "held" {
		t.Errorf("prod %+v waiting %+v", prod, prod.Waiting)
	}
	checkWaitsBeforeProd(t, b, task.ID, api.ID, carried.ID)
	if _, err := svc.Exec(ctx, `UPDATE book.tasks SET state = 'building' WHERE id = $1`, task.ID); err != nil {
		t.Fatal(err)
	}
	checkCarrierTakenBack(t, b, carried.ID)
	if _, err := ro.Exec(ctx, `SELECT decision FROM book.deployments`); err == nil {
		t.Error("the read-only role reads the deployments table, with a person's id and the platform output")
	}
	if _, err := b.Environments(ctx, "nobody"); err == nil {
		t.Error("an unknown tenant is not a 404")
	}
}

// checkWaitsBeforeProd: the task whose revision waits before prod reads as waiting in every
// screen, not as done (live round E7, 2026-12-04), and so does the earlier task its revision
// carries (review of #664); the held one and a rolled-back one wait for nobody.
func checkWaitsBeforeProd(t *testing.T, b *readapi.Book, waiting, held, carried int64) {
	t.Helper()
	ctx := t.Context()
	tasks, err := b.Tasks(ctx, "example-solo", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range tasks {
		if want := map[int64]string{waiting: "prod", carried: "prod"}[it.ID]; it.Waits != want {
			t.Errorf("task %d waits %q in the list, want %q", it.ID, it.Waits, want)
		}
	}
	detail, err := b.Task(ctx, "example-solo", waiting)
	if err != nil || detail.Task.Waits != "prod" || !strings.Contains(detail.Outcome, "not deployed to prod") {
		t.Errorf("the task page reads %+v %q (%v)", detail.Task, detail.Outcome, err)
	}
	over, err := b.Overview(ctx, "example-solo")
	if err != nil || !slices.ContainsFunc(over.Waiting, func(w readapi.Waiting) bool { return w.Task.ID == waiting && w.Task.Waits == "prod" }) {
		t.Errorf("the overview does not ask the owner about prod: %+v (%v)", over.Waiting, err)
	}
	if slices.ContainsFunc(over.Waiting, func(w readapi.Waiting) bool { return w.Task.ID == held }) {
		t.Errorf("the overview asks about a held revision: %+v", over.Waiting)
	}
	// Live round of 2026-12-09 (task 1077): a task whose own card was superseded is carried by the
	// later revision; the owner decides on that one, so only it waits for them.
	if slices.ContainsFunc(over.Waiting, func(w readapi.Waiting) bool { return w.Task.ID == carried }) {
		t.Errorf("the overview asks about a task a later revision carries: %+v", over.Waiting)
	}
	page, err := b.Task(ctx, "example-solo", carried)
	if want := fmt.Sprintf("goes with the revision of #%d", waiting); err != nil || page.Task.Waits != "prod" || !strings.Contains(page.Outcome, want) {
		t.Errorf("the carried task's page reads %+v %q (%v), want %q", page.Task, page.Outcome, err, want)
	}
}

// checkCarrierTakenBack: the carrier went back to Builder while its promotion still waits, so
// nobody decides on its card and the carried task is asked about itself again (review of #679).
func checkCarrierTakenBack(t *testing.T, b *readapi.Book, carried int64) {
	t.Helper()
	ctx := t.Context()
	over, err := b.Overview(ctx, "example-solo")
	if err != nil || !slices.ContainsFunc(over.Waiting, func(w readapi.Waiting) bool { return w.Task.ID == carried && w.Task.Waits == "prod" }) {
		t.Errorf("with its carrier taken back, the carried task is not asked about: %+v (%v)", over.Waiting, err)
	}
	if page, err := b.Task(ctx, "example-solo", carried); err != nil || strings.Contains(page.Outcome, "goes with") {
		t.Errorf("the carried task's page still points at a carrier that waits for nothing: %q (%v)", page.Outcome, err)
	}
}

// A failed first deploy keeps running (rollback_impossible); a later failed deploy rolls back to
// it, so it runs again, though it never held (review of #650).
func TestBookShowsTheRevisionARollbackReturnedTo(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(svc)
	first, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "First deploy"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "Second deploy"})
	if err != nil {
		t.Fatal(err)
	}
	a, b2, c := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	if _, err := svc.Exec(ctx, `INSERT INTO book.deployments (tenant, environment, task_id, revision, previous, decision, result, detail, started_at) VALUES
		('example-solo', 'pilot', $1, $3, NULL, 'auto', 'released', '', now()),
		('example-solo', 'pilot', $1, $4, $3, 'button:U0PERSON1', 'rollback_impossible', '', now()),
		('example-solo', 'pilot', $2, $5, $4, 'auto', 'rolled_back', '', now())`, first.ID, second.ID, a, b2, c); err != nil {
		t.Fatal(err)
	}
	tenant := config.Tenant{Name: "example-solo", Environments: []config.Environment{{Name: "pilot", Promote: "button"}}}
	b := &readapi.Book{Pool: readOnlyPool(t, db), Config: map[string]config.Tenant{"example-solo": tenant}, Mask: mask.NewMasker()}
	got, err := b.Environments(ctx, "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	pilot := got.Environments[0]
	if pilot.Live == nil || pilot.Live.Revision != "bbbbbbb" || pilot.Live.Task == nil || pilot.Live.Task.Title != "First deploy" || pilot.Live.PromotedBy != "person" || pilot.Before != "aaaaaaa" {
		t.Errorf("pilot runs b after the rollback, got %+v live %+v", pilot, pilot.Live)
	}
	if pilot.LastSmoke == nil || pilot.LastSmoke.Result != "rolled_back" {
		t.Errorf("last smoke %+v", pilot.LastSmoke)
	}
}

// A tenant without environments deploys to the single release target after every merge.
func TestBookShowsTheSingleReleaseTarget(t *testing.T) {
	db := pgtest.Start(t)
	b := &readapi.Book{Pool: readOnlyPool(t, db), Config: map[string]config.Tenant{"example-solo": {Name: "example-solo"}}, Mask: mask.NewMasker()}
	got, err := b.Environments(t.Context(), "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Environments) != 1 || got.Environments[0].Name != config.LegacyEnvironment || got.Environments[0].Promote != config.PromoteAuto {
		t.Errorf("got %+v", got.Environments)
	}
}
