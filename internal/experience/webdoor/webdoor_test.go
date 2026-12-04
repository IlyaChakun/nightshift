package webdoor_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/experience/webdoor"
)

var token = strings.Repeat("cd", 24) // built, so no scanner takes it for a credential

type call struct {
	what, tenant, text, source string
	task                       int64
}

type fake struct{ calls []call }

func (f *fake) AddIdea(_ context.Context, t config.Tenant, _, text, source string) (bookdb.BookTask, error) {
	f.calls = append(f.calls, call{"add", t.Name, text, source, 0})
	return bookdb.BookTask{ID: 42}, nil
}

func (f *fake) Reply(_ context.Context, t config.Tenant, id int64, text, source string) error {
	f.calls = append(f.calls, call{"reply", t.Name, text, source, id})
	if id == 9 {
		return fmt.Errorf("%w: task 9 is in released and reads no more messages; add a new task instead", doors.ErrDoor)
	}
	return nil
}

func tenants() map[string]config.Tenant {
	on := config.Tenant{Name: "example-solo"}
	on.Web.Write = true
	return map[string]config.Tenant{"example-solo": on, "example-team": {Name: "example-team"}}
}

func newDoor(t *testing.T) (http.Handler, *fake) {
	t.Helper()
	f := &fake{}
	h, err := webdoor.New(f, tenants(), token)
	if err != nil {
		t.Fatal(err)
	}
	return h, f
}

// req is a same-origin browser request from the page on 127.0.0.1:3100.
func req(method, path, body string, mod ...func(*http.Request)) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), method, "http://127.0.0.1:3100"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://127.0.0.1:3100")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, m := range mod {
		m(r)
	}
	return r
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func signIn(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	w := serve(h, req("POST", "/door/v1/session", `{"token":"`+token+`"}`))
	if w.Code != http.StatusNoContent {
		t.Fatalf("sign in: %d %s", w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == webdoor.Cookie {
			if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/door/" {
				t.Errorf("cookie %+v: want HttpOnly, SameSite=Strict, Path=/door/", c)
			}
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func TestShortTokenRefused(t *testing.T) {
	if _, err := webdoor.New(&fake{}, nil, "short"); err == nil {
		t.Fatal("a short token was accepted")
	}
}

// T1: a signed-in page adds a task and replies; each call reaches the doors with source web.
func TestAddTaskAndReply(t *testing.T) {
	h, f := newDoor(t)
	c := signIn(t, h)
	w := serve(h, req("POST", "/door/v1/tenants/example-solo/tasks", `{"text":"Add a health page"}`, func(r *http.Request) { r.AddCookie(c) }))
	if w.Code != http.StatusCreated || strings.TrimSpace(w.Body.String()) != `{"task":42}` {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	w = serve(h, req("POST", "/door/v1/tenants/example-solo/tasks/7/reply", `{"text":"yes"}`, func(r *http.Request) { r.AddCookie(c) }))
	if w.Code != http.StatusNoContent {
		t.Fatalf("reply: %d %s", w.Code, w.Body)
	}
	want := []call{{"add", "example-solo", "Add a health page", "web", 0}, {"reply", "example-solo", "yes", "web", 7}}
	if fmt.Sprint(f.calls) != fmt.Sprint(want) {
		t.Errorf("calls %v, want %v", f.calls, want)
	}
	w = serve(h, req("POST", "/door/v1/tenants/example-solo/tasks/9/reply", `{"text":"late"}`, func(r *http.Request) { r.AddCookie(c) }))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "reads no more messages") {
		t.Errorf("a reply on a finished task: %d %s", w.Code, w.Body)
	}
}

// T6: every guard refuses before the doors are reached.
func TestGuardsRefuse(t *testing.T) {
	h, f := newDoor(t)
	c := signIn(t, h)
	cookie := func(r *http.Request) { r.AddCookie(c) }
	cases := map[string]struct {
		r    *http.Request
		code int
	}{
		"cross-site POST": {req("POST", "/door/v1/tenants/example-solo/tasks", `{"text":"x"}`, cookie, func(r *http.Request) {
			r.Header.Set("Origin", "https://evil.example")
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}), 403},
		"cross-origin without fetch metadata": {req("POST", "/door/v1/tenants/example-solo/tasks", `{"text":"x"}`, cookie, func(r *http.Request) {
			r.Header.Del("Sec-Fetch-Site")
			r.Header.Set("Origin", "https://evil.example")
		}), 403},
		"foreign Host (DNS rebinding)": {req("POST", "/door/v1/tenants/example-solo/tasks", `{"text":"x"}`, cookie, func(r *http.Request) {
			r.Host = "evil.example:3100"
			r.Header.Set("Origin", "http://evil.example:3100")
		}), 403},
		"form body": {req("POST", "/door/v1/tenants/example-solo/tasks", "text=x", cookie, func(r *http.Request) {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}), 415},
		"no session":           {req("POST", "/door/v1/tenants/example-solo/tasks", `{"text":"x"}`), 401},
		"forged session":       {req("POST", "/door/v1/tenants/example-solo/tasks", `{"text":"x"}`, func(r *http.Request) { r.AddCookie(&http.Cookie{Name: webdoor.Cookie, Value: "00"}) }), 401}, //nolint:gosec // G124: a request's cookie
		"tenant with door off": {req("POST", "/door/v1/tenants/example-team/tasks", `{"text":"x"}`, cookie), 404},
		"unknown tenant":       {req("POST", "/door/v1/tenants/nobody/tasks", `{"text":"x"}`, cookie), 404},
		"GET":                  {req("GET", "/door/v1/tenants/example-solo/tasks", "", cookie), 405},
		"unknown field":        {req("POST", "/door/v1/tenants/example-solo/tasks", `{"text":"x","admin":true}`, cookie), 400},
		"bad task":             {req("POST", "/door/v1/tenants/example-solo/tasks/x/reply", `{"text":"x"}`, cookie), 400},
		"wrong token":          {req("POST", "/door/v1/session", `{"token":"`+strings.Repeat("ef", 24)+`"}`), 401},
	}
	for name, tc := range cases {
		if w := serve(h, tc.r); w.Code != tc.code {
			t.Errorf("%s: %d, want %d (%s)", name, w.Code, tc.code, w.Body)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("a refused request reached the doors: %v", f.calls)
	}
}

// Over TLS the session cookie is Secure; on the loopback page's plain HTTP it cannot be (Safari).
func TestCookieIsSecureOverTLS(t *testing.T) {
	h, _ := newDoor(t)
	r := req("POST", "/door/v1/session", `{"token":"`+token+`"}`)
	r.TLS = &tls.ConnectionState{}
	w := serve(h, r)
	if c := w.Result().Cookies(); len(c) != 1 || !c[0].Secure {
		t.Errorf("cookies over TLS %+v, want one Secure cookie", c)
	}
	if c := signIn(t, h); c.Secure {
		t.Error("a Secure cookie over plain HTTP would be dropped by Safari")
	}
}

func TestLocalhostIsLoopback(t *testing.T) {
	h, _ := newDoor(t)
	for _, host := range []string{"localhost:3100", "[::1]:3100", "127.0.0.1"} {
		r := req("POST", "/door/v1/session", `{"token":"`+token+`"}`, func(r *http.Request) {
			r.Host = host
			r.Header.Del("Origin")
		})
		if w := serve(h, r); w.Code != http.StatusNoContent {
			t.Errorf("%s: %d %s", host, w.Code, w.Body)
		}
	}
}
