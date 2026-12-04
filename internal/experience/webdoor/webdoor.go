// Package webdoor is the write side of the web UI's chat (ADR 0039): POST routes only, each calling
// the doors.Doors method the MCP tool of the same name calls, with source "web". The read side stays
// in readapi. Every write needs a session from the local door token, a same-origin request, a
// loopback Host and a JSON body; a tenant without `web.write` answers as if the routes were absent.
package webdoor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Source is the door recorded with every command from the browser.
const Source = doors.SourceWeb

// Cookie is the session cookie's name; the browser's scripts cannot read it.
const Cookie = "ns_door"

const (
	minTokenLen = 32
	sessionTTL  = 12 * time.Hour
	maxBody     = 64 << 10
)

// Backend is what the routes call: the doors of the terminal and the MCP door.
type Backend interface {
	AddIdea(ctx context.Context, t config.Tenant, repo, text, source string) (bookdb.BookTask, error)
	Reply(ctx context.Context, t config.Tenant, taskID int64, text, source string) error
	Approve(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error
	Continue(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error
	Edit(ctx context.Context, t config.Tenant, taskID int64, card int, note, source string) error
	Reject(ctx context.Context, t config.Tenant, taskID int64, card int, reason, source string) error
	Revisit(ctx context.Context, t config.Tenant, taskID int64, card int, note, source string) error
	Cancel(ctx context.Context, t config.Tenant, taskID int64, source string) error
	Promote(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error
	Hold(ctx context.Context, t config.Tenant, taskID int64, card int, source string) error
}

var _ Backend = (*doors.Doors)(nil)

// Routes lists the method and path patterns the handler serves.
func Routes() []string {
	return []string{
		"POST /door/v1/session",
		"POST /door/v1/tenants/{tenant}/tasks",
		"POST /door/v1/tenants/{tenant}/tasks/{task}/reply",
		"POST /door/v1/tenants/{tenant}/tasks/{task}/decide",
	}
}

// CheckToken refuses a token too short to be a secret.
func CheckToken(token string) error {
	if len(token) < minTokenLen {
		return errors.New("webdoor: the token must be at least 32 characters")
	}
	return nil
}

type server struct {
	b       Backend
	tenants map[string]config.Tenant
	want    [sha256.Size]byte
	now     func() time.Time

	mu       sync.Mutex
	sessions map[[sha256.Size]byte]time.Time // hash of the cookie value → expiry
}

// New returns the handler. token is the local door token the page asks for once.
func New(b Backend, tenants map[string]config.Tenant, token string) (http.Handler, error) {
	if err := CheckToken(token); err != nil {
		return nil, err
	}
	s := &server{b: b, tenants: tenants, want: sha256.Sum256([]byte(token)), now: time.Now, sessions: map[[sha256.Size]byte]time.Time{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /door/v1/session", s.signIn)
	mux.HandleFunc("POST /door/v1/tenants/{tenant}/tasks", s.signedIn(s.addTask))
	mux.HandleFunc("POST /door/v1/tenants/{tenant}/tasks/{task}/reply", s.signedIn(s.reply))
	mux.HandleFunc("POST /door/v1/tenants/{tenant}/tasks/{task}/decide", s.signedIn(s.decide))
	return guard(mux), nil
}

// guard refuses, before any route: a Host that is not a loopback name, a cross-site request, and a
// body that is not JSON. Any method but POST is 405.
func guard(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		problem(w, http.StatusForbidden, "cross-origin", "Forbidden", "the request did not come from this page")
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			problem(w, http.StatusMethodNotAllowed, "method", "Method not allowed", "")
			return
		}
		if !loopbackHost(r.Host) {
			problem(w, http.StatusForbidden, "host", "Forbidden", "the page is served on the loopback address only")
			return
		}
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			problem(w, http.StatusUnsupportedMediaType, "json", "Unsupported media type", "the body is JSON")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		cop.Handler(next).ServeHTTP(w, r)
	})
}

// loopbackHost is true for 127.0.0.1, ::1 and localhost, with any port: a name another site points
// at the loopback address (DNS rebinding) is refused.
func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *server) signIn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	got := sha256.Sum256([]byte(strings.TrimSpace(in.Token)))
	if subtle.ConstantTimeCompare(got[:], s.want[:]) != 1 {
		problem(w, http.StatusUnauthorized, "token", "Unauthorized", "the door token is wrong")
		return
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		problem(w, http.StatusInternalServerError, "internal", "Internal error", "")
		return
	}
	value := hex.EncodeToString(raw[:])
	s.mu.Lock()
	now := s.now()
	for k, exp := range s.sessions {
		if now.After(exp) {
			delete(s.sessions, k)
		}
	}
	s.sessions[sha256.Sum256([]byte(value))] = now.Add(sessionTTL)
	s.mu.Unlock()
	// Secure only over TLS: the page is plain HTTP on the loopback address today, and Safari drops a
	// Secure cookie there (WebKit bugs 231035 and 281149, read 2026-12-04), so the owner could never
	// sign in. HttpOnly and SameSite=Strict always hold.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows the connection, see above
		Name: Cookie, Value: value, Path: "/door/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil, MaxAge: int(sessionTTL.Seconds()),
	})
	w.WriteHeader(http.StatusNoContent)
}

// signedIn lets a request through with a live session, for a tenant that turned the door on.
func (s *server) signedIn(next func(http.ResponseWriter, *http.Request, config.Tenant)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(Cookie)
		ok := false
		if err == nil {
			s.mu.Lock()
			exp, found := s.sessions[sha256.Sum256([]byte(c.Value))]
			ok = found && s.now().Before(exp)
			s.mu.Unlock()
		}
		if !ok {
			problem(w, http.StatusUnauthorized, "session", "Unauthorized", "sign in with the door token")
			return
		}
		t, found := s.tenants[r.PathValue("tenant")]
		if !found || !t.Web.Write {
			problem(w, http.StatusNotFound, "not-found", "Not found", "")
			return
		}
		next(w, r, t)
	}
}

func (s *server) addTask(w http.ResponseWriter, r *http.Request, t config.Tenant) {
	var in struct {
		Text string `json:"text"`
		Repo string `json:"repo"`
	}
	if !decode(w, r, &in) {
		return
	}
	task, err := s.b.AddIdea(r.Context(), t, in.Repo, in.Text, Source)
	if done(w, err) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]int64{"task": task.ID}) //nolint:errchkjson // a map of an int
}

func (s *server) reply(w http.ResponseWriter, r *http.Request, t config.Tenant) {
	id, ok := taskOf(w, r)
	if !ok {
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	if done(w, s.b.Reply(r.Context(), t, id, in.Text, Source)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// decide presses a card's button: the action is the button's, card the version the page read (the
// promotion's id on a promotion card), note the owner's words for edit, revisit and reject. Each
// calls the doors method the MCP tool of that name calls; the doors check the card and the state.
func (s *server) decide(w http.ResponseWriter, r *http.Request, t config.Tenant) {
	id, ok := taskOf(w, r)
	if !ok {
		return
	}
	var in struct {
		Action string `json:"action"`
		Card   int    `json:"card"`
		Note   string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Card < 1 {
		problem(w, http.StatusBadRequest, "bad-card", "Bad request", "card is the version of the card the page shows")
		return
	}
	ctx := r.Context()
	var err error
	switch in.Action {
	case "approve":
		err = s.b.Approve(ctx, t, id, in.Card, Source)
	case "continue":
		err = s.b.Continue(ctx, t, id, in.Card, Source)
	case "edit":
		err = s.b.Edit(ctx, t, id, in.Card, in.Note, Source)
	case "reject":
		err = s.b.Reject(ctx, t, id, in.Card, in.Note, Source)
	case "revisit":
		err = s.b.Revisit(ctx, t, id, in.Card, in.Note, Source)
	case "cancel_task":
		err = s.b.Cancel(ctx, t, id, Source)
	case "promote":
		err = s.b.Promote(ctx, t, id, in.Card, Source)
	case "hold":
		err = s.b.Hold(ctx, t, id, in.Card, Source)
	default:
		problem(w, http.StatusBadRequest, "bad-action", "Bad request", "this button is answered in chat or the terminal")
		return
	}
	if done(w, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func taskOf(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("task"), 10, 64)
	if err != nil || id < 1 {
		problem(w, http.StatusBadRequest, "bad-task", "Bad request", "the task is a number above 0")
		return 0, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		problem(w, http.StatusBadRequest, "bad-body", "Bad request", "the body is one JSON object with the documented fields")
		return false
	}
	return true
}

// done writes the problem for err and says whether it did: a door refusal is 409 with the door's
// own words, so the page can show why (a finished task, a replaced card); anything else is 500.
func done(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, doors.ErrDoor):
		problem(w, http.StatusConflict, "refused", "Refused", strings.TrimPrefix(err.Error(), doors.ErrDoor.Error()+": "))
	default:
		problem(w, http.StatusInternalServerError, "internal", "Internal error", "")
	}
	return true
}

func problem(w http.ResponseWriter, status int, typ, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct { //nolint:errchkjson // a write to the client; nothing to do on failure
		Type   string `json:"type"`
		Title  string `json:"title"`
		Status int    `json:"status"`
		Detail string `json:"detail,omitempty"`
	}{"urn:nightshift:webdoor:" + typ, title, status, detail})
}
