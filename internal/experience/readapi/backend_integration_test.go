package readapi_test

import (
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/experience/readapi"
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
		('example-solo', $1, 'lead.question', 'lead', jsonb_build_object('text', $2::text))`, task.ID, "key "+leak); err != nil {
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
	h, err := b.Health(ctx, "example-solo")
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]bool{}
	for _, s := range h.Signals {
		recorded[s.Name] = s.Recorded
	}
	if !recorded["Book"] || !recorded["Worker: last job started or finished"] || recorded["Code host: last contact"] || recorded["Digest: last sent"] {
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
