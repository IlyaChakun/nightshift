package mcpdoor_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/experience/mcpdoor"
	"github.com/ilyachakun/nightshift/internal/knowledge/memory"
	"github.com/ilyachakun/nightshift/internal/knowledge/search"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// T6 for K4: two tenants behind one remote listener, each with its own token. Each token's
// search and memory return only its tenant's rows; hidden scenarios never leave; quotes are
// masked and capped; every call is a book event with the actor and the words.
func TestDoorSearchAndMemoryStayInTheTokensTenant(t *testing.T) {
	pool := pgtest.Start(t).ServicePool(t)
	ctx := t.Context()
	seedTwoTenants(t, pool)

	d := &doors.Doors{Pool: pool}
	solo := config.Tenant{Name: "example-solo"}
	solo.People.Owner.Chat = "U1"
	team := config.Tenant{Name: "example-team"}
	soloToken, teamToken := strings.Repeat("solo-token-", 4), strings.Repeat("team-token-", 4)
	h, err := mcpdoor.RemoteMux([]mcpdoor.Door{
		{Backend: mcpdoor.Doors{Doors: d, Tenant: solo, Source: mcpdoor.SourceRemote}, Token: soloToken, Name: solo.Name},
		{Backend: mcpdoor.Doors{Doors: d, Tenant: team, Source: mcpdoor.SourceRemote}, Token: teamToken, Name: team.Name},
	}, mcpdoor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	open := func(token string) *mcp.ClientSession {
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer(token)}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		return cs
	}
	text := func(cs *mcp.ClientSession, tool string, args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s %v: %v %+v", tool, args, err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		return string(raw)
	}

	soloCS, teamCS := open(soloToken), open(teamToken)
	got := text(soloCS, mcpdoor.ToolSearch, map[string]any{"words": "export"})
	// The key crosses the cut at 300: it is masked whole first.
	expectOnly(t, "solo search", got, "Solo export outcome", "Team", "hidden", "decision", "sk-ant-", "QUJD", "ghp_")
	var hits struct{ Hits []doors.Found }
	if err := json.Unmarshal([]byte(got), &hits); err != nil || len(hits.Hits) != 3 {
		t.Fatalf("hits %+v, err %v", hits, err)
	}
	for _, h := range hits.Hits {
		if len([]rune(h.Quote)) > search.QuoteLen {
			t.Fatalf("a quote of %d characters", len([]rune(h.Quote)))
		}
	}
	expectOnly(t, "team search", text(teamCS, mcpdoor.ToolSearch, map[string]any{"words": "export", "kinds": []string{"task_outcome"}}), "Team export outcome", "Solo")
	for name, args := range map[string]map[string]any{
		"hidden scenarios by kind": {"words": "export", "kinds": []string{"hidden_scenarios"}},
		"a limit over 10":          {"words": "export", "limit": 11},
	} {
		if res, err := soloCS.CallTool(ctx, &mcp.CallToolParams{Name: mcpdoor.ToolSearch, Arguments: args}); err != nil || !res.IsError {
			t.Fatalf("%s was served: %v %+v", name, err, res)
		}
	}
	expectOnly(t, "solo memory", text(soloCS, mcpdoor.ToolMemory, nil), "Solo tests run", "Team")
	expectOnly(t, "team memory", text(teamCS, mcpdoor.ToolMemory, nil), "Team previews", "Solo")

	var searched, read int
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE kind = $1 AND actor = 'mcp-remote:U1' AND payload->>'words' = 'export'),
		count(*) FILTER (WHERE kind = $2) FROM book.events WHERE tenant = 'example-solo'`, doors.EventSearched, doors.EventMemoryRead).Scan(&searched, &read); err != nil {
		t.Fatal(err)
	}
	if searched != 1 || read != 1 {
		t.Fatalf("solo events: %d searches, %d memory reads; want 1 and 1 (refused calls record nothing)", searched, read)
	}
}

// expectOnly fails unless got holds want and none of the others.
func expectOnly(t *testing.T, what, got, want string, not ...string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Fatalf("%s misses %q: %s", what, want, got)
	}
	for _, n := range not {
		if strings.Contains(got, n) {
			t.Fatalf("%s shows %q: %s", what, n, got)
		}
	}
}

// seedTwoTenants indexes documents and memory pages of example-solo and example-team.
func seedTwoTenants(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := t.Context()
	ix := &search.Index{Pool: pool}
	leak := "sk-ant-" + strings.Repeat("x", 30) // built, so no scanner takes it for a credential
	for _, d := range []search.Document{
		{Tenant: "example-solo", Kind: "task_outcome", Source: "task:1", Title: "Solo export outcome", Body: "export released " + strings.Repeat("a ", 134) + "key " + leak},
		// Review of K4: a key block far longer than the quote, and one without its end line.
		{Tenant: "example-solo", Kind: "note", Source: "task:3", Title: "Solo export key note", Body: "export deploy key " + "-----BEGIN RSA " + "PRIVATE KEY-----\n" + strings.Repeat("QUJD", 400) + "\n-----END RSA " + "PRIVATE KEY-----"},
		{Tenant: "example-solo", Kind: "note", Source: "https://example.test/?t=ghp_" + strings.Repeat("y", 30), Title: "Solo export cut note", Body: "export half key -----BEGIN RSA " + "PRIVATE KEY-----\n" + strings.Repeat("QUJD", 400)},
		{Tenant: "example-solo", Kind: "hidden_scenarios", Source: "task:1", Title: "Solo hidden export", Body: "export hidden scenario", Visibility: "lead_verifier"},
		{Tenant: "example-solo", Kind: "decision", Source: "task:1", Title: "Solo export decision", Body: "export decision"},
		{Tenant: "example-team", Kind: "task_outcome", Source: "task:2", Title: "Team export outcome", Body: "export merged by the team"},
	} {
		if _, err := ix.Add(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	if err := (memory.Store{Pool: pool}).Remember(ctx, "example-solo", "Solo tests run with make test", "chat:U1", now); err != nil {
		t.Fatal(err)
	}
	if err := (memory.Store{Pool: pool}).Remember(ctx, "example-team", "Team previews live on staging", "chat:U2", now); err != nil {
		t.Fatal(err)
	}

}
