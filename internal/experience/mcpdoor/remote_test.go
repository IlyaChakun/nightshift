package mcpdoor_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/experience/mcpdoor"
)

// testToken is built, not written out, so no scanner takes it for a credential.
var testToken = strings.Repeat("test-token-", 5)

// bearer adds the token to every request of an MCP client.
type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if b != "" {
		r.Header.Set("Authorization", "Bearer "+string(b))
	}
	return http.DefaultTransport.RoundTrip(r)
}

func TestRemoteDoorNeedsTheToken(t *testing.T) {
	t.Parallel()
	h, err := mcpdoor.RemoteHandler(&backend{}, testToken, mcpdoor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	for name, auth := range map[string]string{"none": "", "wrong": "Bearer nope", "other scheme": "Basic " + testToken} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, strings.NewReader(`{}`))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, resp.StatusCode)
		}
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	cs, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer(testToken)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != len(mcpdoor.Tools()) {
		t.Fatalf("tools: %+v %v", tools, err)
	}
	for _, tool := range tools.Tools { // T6: no tool reaches a merge, a rollback or the settings
		for _, bad := range []string{"merge", "rollback", "setting", "secret"} {
			if strings.Contains(tool.Name, bad) {
				t.Errorf("the remote door offers %q", tool.Name)
			}
		}
	}
}

func TestRemoteDoorRefusesAShortToken(t *testing.T) {
	t.Parallel()
	if _, err := mcpdoor.RemoteHandler(&backend{}, "short", mcpdoor.Options{}); err == nil {
		t.Fatal("a short token was accepted")
	}
}

func TestValidateListen(t *testing.T) {
	t.Parallel()
	tests := []struct {
		addr string
		ok   bool
	}{
		{"127.0.0.1:8765", true},
		{"localhost:8765", true},
		{"[::1]:8765", true},
		{"0.0.0.0:8765", false},
		{":8765", false},
		{"192.168.1.5:8765", false},
		{"example.org:8765", false},
		{"8765", false},
	}
	for _, tt := range tests {
		if err := mcpdoor.ValidateListen(tt.addr); (err == nil) != tt.ok {
			t.Errorf("%s: err = %v, want ok=%v", tt.addr, err, tt.ok)
		}
	}
}

// tenantBackend answers status with its own tenant's task, so a test sees which tenant it reached.
type tenantBackend struct {
	backend
	title string
}

func (b *tenantBackend) Status(context.Context) ([]doors.TaskLine, error) {
	return []doors.TaskLine{{ID: 1, Title: b.title, State: "grilling"}}, nil
}

// T6: on one shared listener a token reaches its own tenant and never another one.
func TestRemoteMuxRoutesByToken(t *testing.T) {
	t.Parallel()
	tokenA, tokenB := strings.Repeat("tenant-a-", 5), strings.Repeat("tenant-b-", 5)
	h, err := mcpdoor.RemoteMux([]mcpdoor.Door{
		{Backend: &tenantBackend{title: "task of a"}, Token: tokenA},
		{Backend: &tenantBackend{title: "task of b"}, Token: tokenB},
	}, mcpdoor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	for token, want := range map[string]string{tokenA: "task of a", tokenB: "task of b"} {
		client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
		cs, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer(token)}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: mcpdoor.ToolStatus})
		_ = cs.Close()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		if !strings.Contains(string(raw), want) || strings.Count(string(raw), "task of") != 1 {
			t.Errorf("token for %q got %s", want, raw)
		}
	}

	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+tokenA+"x")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("an unknown token: status %d, want 401", resp.StatusCode)
	}
}

func TestRemoteMuxRefusesASharedToken(t *testing.T) {
	t.Parallel()
	if _, err := mcpdoor.RemoteMux([]mcpdoor.Door{{Backend: &backend{}, Token: testToken, Name: "example-solo"}, {Backend: &backend{}, Token: testToken + "2", Name: "example-solo"}}, mcpdoor.Options{}); err == nil {
		t.Fatal("two doors with one name were accepted")
	}
	_, err := mcpdoor.RemoteMux([]mcpdoor.Door{{Backend: &backend{}, Token: testToken}, {Backend: &backend{}, Token: testToken}}, mcpdoor.Options{})
	if err == nil {
		t.Fatal("two tenants with one token were accepted")
	}
	if _, err := mcpdoor.RemoteMux(nil, mcpdoor.Options{}); err == nil {
		t.Fatal("no door was accepted")
	}
}

// Each tenant has its own URL /mcp/<name> (claude.ai refuses two connectors with one URL): the
// token must belong to the tenant the path names; a bare /mcp still works.
func TestRemoteMuxChecksTheTenantInThePath(t *testing.T) {
	t.Parallel()
	tokenA, tokenB := strings.Repeat("tenant-a-", 5), strings.Repeat("tenant-b-", 5)
	h, err := mcpdoor.RemoteMux([]mcpdoor.Door{
		{Backend: &tenantBackend{title: "task of a"}, Token: tokenA, Name: "example-solo"},
		{Backend: &tenantBackend{title: "task of b"}, Token: tokenB, Name: "example-team"},
	}, mcpdoor.Options{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	for _, path := range []string{"/mcp/example-solo", "/mcp", "/mcp/example-solo/"} {
		client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
		cs, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL + path, HTTPClient: &http.Client{Transport: bearer(tokenA)}}, nil)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		_ = cs.Close()
	}
	for _, path := range []string{"/mcp/example-team", "/mcp/example-team/x", "/mcp/other", "/mcp//example-team", "/MCP/example-team", "/x/mcp/example-team", "/mcp/example-solo-x"} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+path, strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer "+tokenA)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("tenant a's token on %s: status %d, want 401", path, resp.StatusCode)
		}
	}
}
