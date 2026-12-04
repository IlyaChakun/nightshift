// Package readapi is the JSON read API of the web UI (ADR 0034, 0035): GET routes only, one
// reader behind each, masked read models, errors as RFC 9457 problem details. The contract is
// schemas/readapi.yaml; a test fails when the routes here and the paths there differ.
package readapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ilyachakun/nightshift/internal/control/flow"
)

// ErrNotFound means the tenant or the task does not exist (404).
var ErrNotFound = errors.New("not found")

// Backend is what the handlers read. Every method only reads.
type Backend interface {
	Tenants(ctx context.Context) ([]Tenant, error)
	Agents(ctx context.Context) ([]Agent, error)
	Tasks(ctx context.Context, tenant string, since time.Time) ([]TaskItem, error)
	Task(ctx context.Context, tenant string, id int64) (TaskDetail, error)
	Instance(ctx context.Context) (Instance, error)
	Overview(ctx context.Context, tenant string) (Overview, error)
	Health(ctx context.Context, tenant string) (Health, error)
	Memory(ctx context.Context, tenant string) (Memory, error)
	Search(ctx context.Context, tenant, words string) ([]Found, error)
	Activity(ctx context.Context, tenant string, q ActivityQuery) (ActivityPage, error)
	Decisions(ctx context.Context, tenant string, since time.Time) (DecisionsView, error)
	Spend(ctx context.Context, since time.Time, days int, tenant string) (Spend, error)
	Rules(ctx context.Context) (Rules, error)
	Tools(ctx context.Context) (Tools, error)
	Environments(ctx context.Context, tenant string) (Environments, error)
	ChatChannel(ctx context.Context, tenant string) (ChatChannel, error)
	ChatThread(ctx context.Context, tenant string, id int64, after time.Time) (ChatThreadView, error)
}

// Tenant is one tenant as the Tenants screen shows it; never people's chat or code host ids.
type Tenant struct {
	Name    string   `json:"name"`
	Profile string   `json:"profile"`
	Repos   []string `json:"repos"`
	Chat    string   `json:"chat,omitempty"`
	Tracker string   `json:"tracker,omitempty"`
	Door    Door     `json:"door"`
	Review  Review   `json:"review"`
}

// Door is the tenant's MCP door.
type Door struct {
	Remote   bool     `json:"remote"`
	ToolsOff []string `json:"tools_off"`
}

// Review is the tenant's review policy.
type Review struct {
	Mode   string  `json:"mode"`
	Sample float64 `json:"sample,omitempty"`
}

// Agent is one role with its prompt.
type Agent struct {
	Name   string            `json:"name"`
	Access string            `json:"access"`
	Skills []string          `json:"skills"`
	Model  map[string]string `json:"model"`
	Effort string            `json:"effort,omitempty"`
	Limits struct {
		Minutes int `json:"minutes"`
		Tokens  int `json:"tokens"`
	} `json:"limits"`
	Prompt string `json:"prompt"`
}

// TaskItem is one task line.
type TaskItem struct {
	ID      int64     `json:"id"`
	Title   string    `json:"title"`
	State   string    `json:"state"`
	Repo    string    `json:"repo"`
	PR      int       `json:"pr,omitempty"`
	Updated time.Time `json:"updated"`
	// Waits names the environment the task's merged revision waits before for a person's Promote.
	Waits string `json:"waits,omitempty"`
}

// TaskDetail is one task, the states it passed and its masked timeline.
type TaskDetail struct {
	Task     TaskItem        `json:"task"`
	PRURL    string          `json:"pr_url,omitempty"`
	Outcome  string          `json:"outcome,omitempty"`
	Spec     *SpecView       `json:"spec,omitempty"`
	Totals   Totals          `json:"totals"`
	Path     []PathStep      `json:"path"`
	Timeline []TimelineEntry `json:"timeline"`
}

// SpecView is what Lead's latest spec promises: the goal and each acceptance criterion as a sentence.
type SpecView struct {
	Title    string   `json:"title"`
	Goal     string   `json:"goal"`
	Criteria []string `json:"criteria"`
}

// Totals adds up a task's agent runs. Seconds spans the first start to the last finish.
type Totals struct {
	Runs    int64   `json:"runs"`
	CostUSD float64 `json:"cost_usd"`
	Seconds int64   `json:"seconds"`
}

// PathStep is a state the task reached and when.
type PathStep struct {
	State string    `json:"state"`
	At    time.Time `json:"at"`
}

// TimelineEntry is one masked line of the task's history.
type TimelineEntry struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	What string    `json:"what"`
	Full string    `json:"full,omitempty"`
}

// Routes returns the method and path patterns the handler serves; the contract test compares
// them with the paths of schemas/readapi.yaml.
func Routes() []string {
	return []string{
		"GET /api/v1/tenants",
		"GET /api/v1/overview",
		"GET /api/v1/agents",
		"GET /api/v1/flow",
		"GET /api/v1/tenants/{tenant}/tasks",
		"GET /api/v1/tenants/{tenant}/tasks/{task}",
		"GET /api/v1/tenants/{tenant}/overview",
		"GET /api/v1/tenants/{tenant}/health",
		"GET /api/v1/tenants/{tenant}/memory",
		"GET /api/v1/tenants/{tenant}/search",
		"GET /api/v1/tenants/{tenant}/activity",
		"GET /api/v1/tenants/{tenant}/decisions",
		"GET /api/v1/spend",
		"GET /api/v1/rules",
		"GET /api/v1/tools",
		"GET /api/v1/tenants/{tenant}/environments",
		"GET /api/v1/tenants/{tenant}/chat",
		"GET /api/v1/tenants/{tenant}/chat/{task}",
	}
}

const (
	minTokenLen = 32
	defaultDays = 7
	maxDays     = 30
)

// CheckToken refuses a token too short to be a secret.
func CheckToken(token string) error {
	if len(token) < minTokenLen {
		return errors.New("readapi: the token must be at least 32 characters")
	}
	return nil
}

// New returns the handler. Every request needs `Authorization: Bearer <token>`; a method other
// than GET gets 405, never reaching a reader.
func New(b Backend, token string) (http.Handler, error) {
	if err := CheckToken(token); err != nil {
		return nil, err
	}
	want := sha256.Sum256([]byte(token))
	s := &server{b: b}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/tenants", s.tenants)
	mux.HandleFunc("GET /api/v1/overview", func(w http.ResponseWriter, r *http.Request) { v, err := s.b.Instance(r.Context()); reply(w, err, v) })
	mux.HandleFunc("GET /api/v1/agents", s.agents)
	mux.HandleFunc("GET /api/v1/flow", s.flow)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/tasks", s.tasks)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/tasks/{task}", s.task)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/overview", s.overview)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/health", s.health)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/memory", s.memory)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/search", s.search)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/activity", s.activity)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/decisions", s.decisions)
	mux.HandleFunc("GET /api/v1/spend", s.spend)
	mux.HandleFunc("GET /api/v1/rules", func(w http.ResponseWriter, r *http.Request) { v, err := s.b.Rules(r.Context()); reply(w, err, v) })
	mux.HandleFunc("GET /api/v1/tools", func(w http.ResponseWriter, r *http.Request) { v, err := s.b.Tools(r.Context()); reply(w, err, v) })
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/environments", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.b.Environments(r.Context(), r.PathValue("tenant"))
		reply(w, err, v)
	})
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/chat", s.chatChannel)
	mux.HandleFunc("GET /api/v1/tenants/{tenant}/chat/{task}", s.chatThread)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := sha256.Sum256([]byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")))
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="nightshift"`)
			problem(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	}), nil
}

type server struct{ b Backend }

func (s *server) tenants(w http.ResponseWriter, r *http.Request) {
	v, err := s.b.Tenants(r.Context())
	reply(w, err, map[string]any{"tenants": nonNil(v)})
}

func (s *server) agents(w http.ResponseWriter, r *http.Request) {
	v, err := s.b.Agents(r.Context())
	reply(w, err, map[string]any{"agents": nonNil(v)})
}

// daysOf reads ?days= (1 to 30, default 7) or answers 400.
func daysOf(w http.ResponseWriter, r *http.Request) (int, bool) {
	days := defaultDays
	if q := r.URL.Query().Get("days"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 || n > maxDays {
			problem(w, http.StatusBadRequest, "bad-days", "Bad request", "days must be a number from 1 to 30")
			return 0, false
		}
		days = n
	}
	return days, true
}

func (s *server) tasks(w http.ResponseWriter, r *http.Request) {
	days, ok := daysOf(w, r)
	if !ok {
		return
	}
	v, err := s.b.Tasks(r.Context(), r.PathValue("tenant"), time.Now().AddDate(0, 0, -days))
	reply(w, err, map[string]any{"tasks": nonNil(v)})
}

func (s *server) task(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("task"), 10, 64)
	if err != nil || id < 1 {
		problem(w, http.StatusBadRequest, "bad-task", "Bad request", "the task is a number above 0")
		return
	}
	v, err := s.b.Task(r.Context(), r.PathValue("tenant"), id)
	reply(w, err, v)
}

func (s *server) overview(w http.ResponseWriter, r *http.Request) {
	v, err := s.b.Overview(r.Context(), r.PathValue("tenant"))
	reply(w, err, v)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	v, err := s.b.Health(r.Context(), r.PathValue("tenant"))
	reply(w, err, v)
}

func (s *server) memory(w http.ResponseWriter, r *http.Request) {
	v, err := s.b.Memory(r.Context(), r.PathValue("tenant"))
	reply(w, err, v)
}

func (s *server) decisions(w http.ResponseWriter, r *http.Request) {
	days, ok := daysOf(w, r)
	if !ok {
		return
	}
	v, err := s.b.Decisions(r.Context(), r.PathValue("tenant"), time.Now().AddDate(0, 0, -days))
	reply(w, err, v)
}

func (s *server) spend(w http.ResponseWriter, r *http.Request) {
	days, ok := daysOf(w, r)
	if !ok {
		return
	}
	v, err := s.b.Spend(r.Context(), time.Now().AddDate(0, 0, -days), days, r.URL.Query().Get("tenant"))
	reply(w, err, v)
}

func (s *server) activity(w http.ResponseWriter, r *http.Request) {
	q := ActivityQuery{Group: r.URL.Query().Get("group")}
	if _, ok := groups()[q.Group]; q.Group != "" && !ok {
		problem(w, http.StatusBadRequest, "bad-group", "Bad request", "group is tasks, lead, jobs or memory")
		return
	}
	for name, dst := range map[string]*int64{"before": &q.Before, "task": &q.Task} {
		if v := r.URL.Query().Get(name); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				problem(w, http.StatusBadRequest, "bad-"+name, "Bad request", name+" is a number")
				return
			}
			*dst = n
		}
	}
	p, err := s.b.Activity(r.Context(), r.PathValue("tenant"), q)
	if err == nil {
		p.Events = nonNil(p.Events)
		p.Next = p.next(r.URL.Path, q)
	}
	reply(w, err, p)
}

// maxWords bounds a search so a query is words, not a document.
const maxWords = 200

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	words := strings.TrimSpace(r.URL.Query().Get("q"))
	if words == "" || utf8.RuneCountInString(words) > maxWords {
		problem(w, http.StatusBadRequest, "bad-query", "Bad request", "q is one to 200 characters of words")
		return
	}
	v, err := s.b.Search(r.Context(), r.PathValue("tenant"), words)
	reply(w, err, map[string]any{"hits": nonNil(v)})
}

// flowView is derived from the state machine on every call, never listed by hand.
type flowView struct {
	States []flowState `json:"states"`
	Moves  []flowMove  `json:"moves"`
}

type flowState struct {
	Name  string `json:"name"`
	Group string `json:"group"`
}

type flowMove struct {
	From  string `json:"from"`
	Event string `json:"event"`
	To    string `json:"to"`
}

func (s *server) flow(w http.ResponseWriter, _ *http.Request) {
	v := flowView{States: []flowState{}, Moves: []flowMove{}}
	for _, st := range flow.All() {
		g := "idle"
		switch {
		case st.Ended():
			g = "ended"
		case st.WaitsForOwner():
			g = "waiting"
		case st.InProgress():
			g = "working"
		}
		v.States = append(v.States, flowState{Name: string(st), Group: g})
	}
	for _, e := range flow.Edges() {
		v.Moves = append(v.Moves, flowMove{From: string(e.From), Event: string(e.On), To: string(e.To)})
	}
	reply(w, nil, v)
}

// reply writes body, or the problem for err. Lists are sent as `[]`, never null, so a client
// needs no guard.
func reply(w http.ResponseWriter, err error, body any) {
	if errors.Is(err, ErrNotFound) {
		problem(w, http.StatusNotFound, "not-found", "Not found", "")
		return
	}
	if err != nil {
		problem(w, http.StatusInternalServerError, "internal", "Internal error", "")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body) //nolint:errchkjson // bodies are this package's own types
}

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

func problem(w http.ResponseWriter, status int, typ, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct { //nolint:errchkjson // a write to the client; nothing to do on failure
		Type   string `json:"type"`
		Title  string `json:"title"`
		Status int    `json:"status"`
		Detail string `json:"detail,omitempty"`
	}{"urn:nightshift:readapi:" + typ, title, status, detail})
}
