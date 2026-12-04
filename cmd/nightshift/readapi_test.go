package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/customization/config"
)

var testUIToken = strings.Repeat("ab", 24) // built, so no scanner takes it for a credential

func uiSecret(t *testing.T, dir, name, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}

func readAPIStatus(t *testing.T, url, token string) int {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	var lastErr error
	for range 50 {
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			return resp.StatusCode
		}
		lastErr = err
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal(lastErr)
	return 0
}

// The read API is off without the ui_token secret and serves with it, token required; the pool
// is lazy, so the flow route answers without a database.
func TestReadAPIStartsOnlyWithItsToken(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	inst := &config.Instance{Tenants: map[string]config.Tenant{}}
	dir := t.TempDir()
	addr := freeAddr(t)
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(t.Context())
	startReadAPI(ctx, &wg, log, inst, config.Secrets{Dir: dir}, nil, t.TempDir(), t.TempDir(), addr, "")
	if ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", addr); err != nil {
		t.Fatalf("the API listens without a token: %v", err)
	} else {
		_ = ln.Close()
	}

	uiSecret(t, dir, secretUIToken, testUIToken)
	uiSecret(t, dir, secretReadAPIDB, "postgres://readapi_ro:x@127.0.0.1:1/book")
	startReadAPI(ctx, &wg, log, inst, config.Secrets{Dir: dir}, nil, t.TempDir(), t.TempDir(), addr, "")
	if got := readAPIStatus(t, "http://"+addr+"/api/v1/flow", ""); got != http.StatusUnauthorized {
		t.Errorf("no token: %d, want 401", got)
	}
	if got := readAPIStatus(t, "http://"+addr+"/api/v1/flow", testUIToken); got != http.StatusOK {
		t.Errorf("with token: %d, want 200", got)
	}
	cancel()
	wg.Wait()

	// A non-loopback address keeps it shut.
	startReadAPI(t.Context(), &wg, log, inst, config.Secrets{Dir: dir}, nil, t.TempDir(), t.TempDir(), "0.0.0.0:0", "")
	wg.Wait()
}

func TestOnHostAddr(t *testing.T) {
	one := func(ip string) func(context.Context, string) ([]net.IP, error) {
		return func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP(ip)}, nil }
	}
	got, err := onHostAddr(t.Context(), "127.0.0.1:8099", "nightshift-readapi", one("10.1.2.3"))
	if err != nil || got != "10.1.2.3:8099" {
		t.Fatalf("got %q, %v; want the private address on the same port", got, err)
	}
	if _, err := onHostAddr(t.Context(), "127.0.0.1:8099", "nightshift-readapi", one("8.8.8.8")); err == nil {
		t.Fatal("a public address must be refused")
	}
}

// The chat door answers under /door/ only with its own secret; the read API's token never opens
// it, and without the secret /door/ falls to the read API, which refuses it.
func TestWebDoorBesideReadAPI(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	inst := &config.Instance{Tenants: map[string]config.Tenant{}}
	dir := t.TempDir()
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	post := func(h http.Handler) int {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "http://127.0.0.1:3100/door/v1/session", strings.NewReader(`{"token":"`+testUIToken+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := post(withWebDoor(t.Context(), log, api, nil, inst, config.Secrets{Dir: dir})); got != http.StatusTeapot {
		t.Errorf("without the secret: %d, want the read API", got)
	}
	uiSecret(t, dir, secretDoorToken, strings.Repeat("d", 40))
	h := withWebDoor(t.Context(), log, api, nil, inst, config.Secrets{Dir: dir})
	if got := post(h); got != http.StatusUnauthorized {
		t.Errorf("the read API's token at the door: %d, want 401", got)
	}
	r := httptest.NewRequestWithContext(t.Context(), "GET", "http://127.0.0.1:3100/api/v1/flow", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTeapot {
		t.Errorf("/api/ with the door on: %d, want the read API", w.Code)
	}
}
