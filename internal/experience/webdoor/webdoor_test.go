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

func (f *fake) click(what string, t config.Tenant, id int64, card int, note string) error {
	f.calls = append(f.calls, call{what, t.Name, fmt.Sprint(card, " ", note), "web", id})
	if card == 1 {
		return fmt.Errorf("%w: task %d waits on card 2, not 1; read the inbox again", doors.ErrDoor, id)
	}
	return nil
}

func (f *fake) Approve(_ context.Context, t config.Tenant, id int64, card int, _ string) error {
	return f.click("approve", t, id, card, "")
}

func (f *fake) Continue(_ context.Context, t config.Tenant, id int64, card int, _ string) error {
	return f.click("continue", t, id, card, "")
}

func (f *fake) Edit(_ context.Context, t config.Tenant, id int64, card int, note, _ string) error {
	return f.click("edit", t, id, card, note)
}

func (f *fake) Reject(_ context.Context, t config.Tenant, id int64, card int, note, _ string) error {
	return f.click("reject", t, id, card, note)
}

func (f *fake) Revisit(_ context.Context, t config.Tenant, id int64, card int, note, _ string) error {
	return f.click("revisit", t, id, card, note)
}

func (f *fake) Cancel(_ context.Context, t config.Tenant, id int64, _ string) error {
	return f.click("cancel", t, id, 0, "")
}

func (f *fake) Promote(_ context.Context, t config.Tenant, id int64, card int, _ string) error {
	return f.click("promote", t, id, card, "")
}

func (f *fake) Hold(_ context.Context, t config.Tenant, id int64, card int, _ string) error {
	return f.click("hold", t, id, card, "")
}

// T1: each button reaches the doors method of its name with the card and the note; a refusal is a
// 409 with the door's words; an unknown action or a missing card never reaches the doors.
func TestDecide(t *testing.T) {
	h, f := newDoor(t)
	c := signIn(t, h)
	post := func(body string) *httptest.ResponseRecorder {
		return serve(h, req("POST", "/door/v1/tenants/example-solo/tasks/7/decide", body, func(r *http.Request) { r.AddCookie(c) }))
	}
	for _, a := range []string{"approve", "continue", "edit", "reject", "revisit", "cancel_task", "promote", "hold"} {
		if w := post(`{"action":"` + a + `","card":2,"note":"why"}`); w.Code != http.StatusNoContent {
			t.Errorf("%s: %d %s", a, w.Code, w.Body)
		}
	}
	want := "[{approve example-solo 2  web 7} {continue example-solo 2  web 7} {edit example-solo 2 why web 7} {reject example-solo 2 why web 7} {revisit example-solo 2 why web 7} {cancel example-solo 0  web 7} {promote example-solo 2  web 7} {hold example-solo 2  web 7}]"
	if got := fmt.Sprint(f.calls); got != want {
		t.Errorf("calls\n%s\nwant\n%s", got, want)
	}
	if w := post(`{"action":"approve","card":1}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "read the inbox again") {
		t.Errorf("a replaced card: %d %s", w.Code, w.Body)
	}
	n := len(f.calls)
	for _, body := range []string{`{"action":"merge","card":2}`, `{"action":"approve"}`, `{"action":"approve","card":0}`} {
		if w := post(body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", body, w.Code)
		}
	}
	if len(f.calls) != n {
		t.Errorf("a bad click reached the doors: %v", f.calls[n:])
	}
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
