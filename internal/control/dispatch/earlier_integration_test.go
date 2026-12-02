package dispatch_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
	"github.com/ilyachakun/nightshift/internal/knowledge/search"
)

// seedEarlierWork gives the rig's tenant an earlier outcome that matches the goal, an unverified
// one, another tenant's one and a rule that fired on another task on the path the spec names.
func (r *rig) seedEarlierWork() {
	r.t.Helper()
	ctx := r.t.Context()
	spec := `{"title":"feat: CSV export","goal":"Export the report as CSV with a header row.",
		"acceptance_criteria":[{"id":"AC-1","given":"a report","when":"the owner exports it","then":"internal/export/csv.go writes a header and internal/export_csv/ keeps its tests"}],
		"tasks":[{"id":"T-1","title":"feat: CSV export"}]}`
	if _, err := r.q.AppendEvent(ctx, bookdb.AppendEventParams{Tenant: "example-solo", TaskID: pgtype.Int8{Int64: r.task.ID, Valid: true}, Kind: "lead.spec", Actor: "lead", Payload: []byte(spec)}); err != nil {
		r.t.Fatal(err)
	}
	ix := &search.Index{Pool: r.c.Pool}
	for _, d := range []search.Document{
		{Tenant: "example-solo", Kind: "task_outcome", Source: "task:901", Title: "Export the report as CSV", Body: "Released. The CSV export needed a BOM for spreadsheets."},
		{Tenant: "example-solo", Kind: "task_outcome", Source: "task:902", Title: "Unverified CSV export", Body: "CSV export report header", Status: "proposed"},
		{Tenant: "example-team", Kind: "task_outcome", Source: "task:903", Title: "Team CSV export", Body: "CSV export report header"},
	} {
		if _, err := ix.Add(ctx, d); err != nil {
			r.t.Fatal(err)
		}
	}
	other, err := r.q.CreateTask(ctx, bookdb.CreateTaskParams{Tenant: "example-solo", Repo: "example/app", Title: "earlier"})
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.c.Pool.Exec(ctx, `INSERT INTO book.findings (tenant, task_id, rule_id, category, severity, layer_caught, message, path)
		VALUES ('example-solo', $1, 'go/unchecked-close', 'code', 'block', 'L2', 'Close error is not checked', 'internal/export/csv.go'),
		       ('example-solo', $1, 'wild/underscore', 'code', 'block', 'L2', 'an underscore is no wildcard', 'internal/exportXcsv/a.go')`, other.ID); err != nil {
		r.t.Fatal(err)
	}
	// Review of K5: a finding of an acceptance job may paraphrase another task's hidden scenarios.
	accept, err := r.q.EnqueueJob(ctx, bookdb.EnqueueJobParams{Tenant: "example-solo", TaskID: other.ID, Role: "verifier", Provider: "fake", Payload: []byte(`{"inputs":{"mode":"acceptance"}}`)})
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.c.Pool.Exec(ctx, `INSERT INTO book.findings (tenant, task_id, job_id, rule_id, category, severity, layer_caught, message, path)
		VALUES ('example-solo', $1, $2, 'acceptance/hidden', 'acceptance', 'block', 'L6', 'expected the hidden total row', 'internal/export/csv.go')`, other.ID, accept.ID); err != nil {
		r.t.Fatal(err)
	}
}

func promptOf(t *testing.T, j bookdb.BookJob) string {
	t.Helper()
	var job jobsapi.Job
	if err := json.Unmarshal(j.Payload, &job); err != nil {
		t.Fatal(err)
	}
	return job.Prompt
}

// K5: Builder's and the Verifier's prompts carry the tenant's matching earlier outcome and the
// rule that fired on the spec's path; never an unverified outcome or another tenant's; and the
// book records what each job got.
func TestEarlierWorkReachesBuilderAndVerifier(t *testing.T) {
	r := newRig(t)
	r.seedEarlierWork()
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.withVerifier()
	r.toReview("feature.txt")
	r.advance() // review: the Verifier job is queued
	for role, prompt := range map[string]string{"builder": promptOf(t, r.lastJob()), "verifier": promptOf(t, r.verifierJob())} {
		for _, want := range []string{"Earlier work in this project", "task:901", "BOM", "go/unchecked-close"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s prompt misses %q:\n%s", role, want, prompt)
			}
		}
		if _, part, _ := strings.Cut(prompt, "\n\nEarlier work in this project"); len(strings.Fields(part)) > 150 {
			t.Errorf("%s part has %d words", role, len(strings.Fields(part)))
		}
		for _, bad := range []string{"task:902", "task:903", "Team CSV", "wild/underscore", "hidden total row"} {
			if strings.Contains(prompt, bad) {
				t.Errorf("%s prompt shows %q", role, bad)
			}
		}
	}
	rows, err := r.c.Pool.Query(t.Context(), `SELECT payload->>'role', payload->'documents'->>0, payload->'rules'->>0 FROM book.events WHERE task_id = $1 AND kind = 'context.earlier' ORDER BY id`, r.task.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var role, doc, rule string
		if err := rows.Scan(&role, &doc, &rule); err != nil {
			t.Fatal(err)
		}
		got = append(got, role+" "+doc+" "+rule)
	}
	if strings.Join(got, ",") != "builder task:901 go/unchecked-close,verifier task:901 go/unchecked-close" {
		t.Fatalf("events %q", got)
	}
}
