package lessons_test

import (
	"testing"

	"github.com/ilyachakun/nightshift/internal/knowledge/lessons"
	"github.com/ilyachakun/nightshift/internal/knowledge/search"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// T3 for K6: two tenants find the same lesson, neither finds the other's outcome; a changed card
// supersedes its document, an unchanged one writes nothing, a removed one leaves the index.
func TestTwoTenantsFindTheSameLesson(t *testing.T) {
	ix := &search.Index{Pool: pgtest.Start(t).ServicePool(t)}
	ctx := t.Context()
	card := lessons.Card{ID: "lockfile-absent", Title: "A lockfile declared and absent", Symptom: "The install reaches an unknown host.",
		Cause: "No lockfile is committed.", Fix: "Commit the lockfile.", Notice: "A new host on a first task.", Status: "active"}
	index(t, ix, []lessons.Card{card}, 1, 0)
	index(t, ix, []lessons.Card{card}, 0, 0) // unchanged: nothing written
	for _, d := range []search.Document{
		{Tenant: "example-solo", Kind: "task_outcome", Source: "task:1", Title: "Solo lockfile outcome", Body: "lockfile committed"},
		{Tenant: "example-team", Kind: "task_outcome", Source: "task:2", Title: "Team lockfile outcome", Body: "lockfile committed"},
	} {
		if _, err := ix.Add(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ tenant, mine, theirs string }{
		{"example-solo", "task:1", "task:2"},
		{"example-team", "task:2", "task:1"},
	} {
		for _, r := range []search.Reader{search.ReaderLead, search.ReaderBuilder, search.ReaderDoor} {
			sources := foundSources(t, ix, r, c.tenant, "lockfile")
			if !sources["lesson:lockfile-absent"] || !sources[c.mine] || sources[c.theirs] {
				t.Fatalf("%s as %s found %v", c.tenant, r, sources)
			}
		}
	}
	if _, err := ix.Read(ctx, search.ReaderChat, search.FactoryScope, "lockfile", nil, 10); err == nil {
		t.Fatal("a reader named the factory scope as its tenant")
	}
	card.Fix = "Commit the lockfile for the platforms in use."
	index(t, ix, []lessons.Card{card}, 1, 0)
	if hits, _ := ix.Read(ctx, search.ReaderChat, "example-solo", "platforms", nil, 10); len(hits) != 1 {
		t.Fatalf("the changed card: %+v", hits)
	}
	index(t, ix, nil, 0, 1)
	if hits, _ := ix.Read(ctx, search.ReaderChat, "example-solo", "lockfile", []string{lessons.Kind}, 10); len(hits) != 0 {
		t.Fatalf("a removed card is still found: %+v", hits)
	}
}

func foundSources(t *testing.T, ix *search.Index, r search.Reader, tenant, words string) map[string]bool {
	t.Helper()
	hits, err := ix.Read(t.Context(), r, tenant, words, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, h := range hits {
		out[h.Source] = true
	}
	return out
}

func index(t *testing.T, ix *search.Index, cards []lessons.Card, wantAdded, wantDropped int) {
	t.Helper()
	added, dropped, err := lessons.Index(t.Context(), ix.Pool, cards)
	if err != nil || added != wantAdded || dropped != wantDropped {
		t.Fatalf("added %d, dropped %d, err %v; want %d and %d", added, dropped, err, wantAdded, wantDropped)
	}
}

// Review of K6: two starts index at once and leave one active document per card; tenant code
// cannot write the factory scope.
func TestConcurrentStartsLeaveOneLesson(t *testing.T) {
	ix := &search.Index{Pool: pgtest.Start(t).ServicePool(t)}
	cards := []lessons.Card{{ID: "slow-start", Title: "A slow start", Symptom: "s", Cause: "c", Fix: "f", Notice: "n", Status: "active"}}
	errs := make(chan error, 2)
	for range 2 {
		go func() { _, _, err := lessons.Index(t.Context(), ix.Pool, cards); errs <- err }()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := ix.Pool.QueryRow(t.Context(), `SELECT count(*) FROM book.documents WHERE tenant = $1 AND status = 'active'`, search.FactoryScope).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d active lessons, err %v", n, err)
	}
	if _, err := ix.Add(t.Context(), search.Document{Tenant: search.FactoryScope, Kind: "learning", Title: "x", Body: "x"}); err == nil {
		t.Fatal("a document was added to the factory scope outside the lesson cards")
	}
}
