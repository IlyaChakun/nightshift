package readapi_test

import (
	"os"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/experience/readapi"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// T3: tasks and the timeline come from the book through the SELECT-only role; a planted secret is
// masked, a person's id is not shown, another tenant's task is a 404, and the role cannot write.
func TestBookReadsTasksAndTimelineAsReadOnlyRole(t *testing.T) {
	db := pgtest.Start(t)
	svc := db.ServicePool(t)
	ctx := t.Context()
	if _, err := db.Owner.ExecContext(ctx, `ALTER ROLE readapi_ro LOGIN PASSWORD 'test-only'`); err != nil {
		t.Fatal(err)
	}
	ro := db.Pool(t, "readapi_ro")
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
	if _, err := ro.Exec(ctx, `SELECT * FROM book.outbox`); err == nil {
		t.Error("the read role read the outbox")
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
