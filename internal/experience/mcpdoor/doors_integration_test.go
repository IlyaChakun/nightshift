package mcpdoor_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/experience/mcpdoor"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// T3, review of the read tools: a job's failure reason that quotes a credential reaches a remote
// client masked, and another tenant's task is not shown.
func TestTimelineIsMaskedAndStaysInItsTenant(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	q := bookdb.New(pool)
	task, err := q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	job, err := q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: "example-solo", TaskID: task.ID, Role: "builder", Provider: "claude-sub", Payload: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	leak := "sk-ant-" + strings.Repeat("x", 30) // built, so no scanner takes it for a credential
	if _, err := pool.Exec(ctx, `UPDATE book.jobs SET finished_at = now(), exit_reason = 'error', result = $2 WHERE id = $1`,
		job.ID, `{"error":"auth failed: `+leak+`"}`); err != nil {
		t.Fatal(err)
	}
	d := mcpdoor.Doors{Doors: &doors.Doors{Pool: pool}, Tenant: config.Tenant{Name: "example-solo"}, Source: mcpdoor.SourceRemote}
	entries, err := d.Timeline(ctx, task.ID)
	if err != nil || len(entries) == 0 {
		t.Fatalf("entries %+v, err %v", entries, err)
	}
	var all strings.Builder
	for _, e := range entries {
		all.WriteString(e.Who + " " + e.What + " " + e.Full + "\n")
	}
	if strings.Contains(all.String(), leak) || !strings.Contains(all.String(), "auth failed") {
		t.Fatalf("the timeline must keep the reason and mask the key:\n%s", all.String())
	}
	other := mcpdoor.Doors{Doors: &doors.Doors{Pool: pool}, Tenant: config.Tenant{Name: "example-team"}, Source: mcpdoor.SourceRemote}
	if _, err := other.Timeline(ctx, task.ID); err == nil {
		t.Fatal("another tenant read the task's timeline")
	}
	if _, err := other.Task(ctx, task.ID); err == nil {
		t.Fatal("another tenant read the task's head")
	}
	if head, err := d.Task(ctx, task.ID); err != nil || head.ID != task.ID || head.State != task.State {
		t.Fatalf("head %+v, err %v", head, err)
	}
	mine, err := d.Recent(ctx, time.Now().Add(-time.Hour))
	if err != nil || len(mine) != 1 || mine[0].ID != task.ID {
		t.Fatalf("recent %+v, err %v", mine, err)
	}
	if theirs, err := other.Recent(ctx, time.Now().Add(-time.Hour)); err != nil || len(theirs) != 0 {
		t.Fatalf("another tenant's recent shows %+v, err %v", theirs, err)
	}
}
