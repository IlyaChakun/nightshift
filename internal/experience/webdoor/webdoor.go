// Package webdoor is the write side of the web UI's chat (ADR 0039): POST routes only, each calling
// the doors.Doors method the MCP tool of the same name calls, with source "web". The read side stays
// in readapi. Every write needs a same-origin request, a loopback Host and a JSON body; a tenant
// without `web.write` answers as if the routes were absent. There is no sign-in: the page is local
// only (the owner's decision of 2026-12-04, docs/decisions.md).
package webdoor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Source is the door recorded with every command from the browser.
const Source = doors.SourceWeb

const maxBody = 64 << 10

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
		"POST /door/v1/tenants/{tenant}/tasks",
		"POST /door/v1/tenants/{tenant}/tasks/{task}/reply",
		"POST /door/v1/tenants/{tenant}/tasks/{task}/decide",
	}
}

type server struct {
	b       Backend
	tenants map[string]config.Tenant
}

// New returns the handler.
func New(b Backend, tenants map[string]config.Tenant) http.Handler {
	s := &server{b: b, tenants: tenants}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /door/v1/tenants/{tenant}/tasks", s.writable(s.addTask))
	mux.HandleFunc("POST /door/v1/tenants/{tenant}/tasks/{task}/reply", s.writable(s.reply))
	mux.HandleFunc("POST /door/v1/tenants/{tenant}/tasks/{task}/decide", s.writable(s.decide))
	return guard(mux)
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

// writable lets a request through for a tenant that turned the door on.
func (s *server) writable(next func(http.ResponseWriter, *http.Request, config.Tenant)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
