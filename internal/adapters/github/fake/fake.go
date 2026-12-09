// Package fake is a twin of the code host for tests: an HTTP server that speaks the REST
// subset the github adapter uses, keeps pull requests in memory, and lets a test script CI,
// reviews, merges and new heads.
package fake

import (
	"crypto/sha1" //nolint:gosec // G505: fake commit ids, not security
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Check is a scripted check run.
type Check struct {
	Name, Status, Conclusion string
	Fork                     bool // run for a pull request from a fork
	Deleted                  bool // that fork is gone
	// Summary is the output of the run; Annotations are its messages ("path:line: text").
	Summary     string
	Annotations []string
	// HostNote is a note the code host itself puts on the run, with no file line.
	HostNote string
	// Log makes the run a GitHub Actions job with this log, served the way the code host
	// serves it: a redirect from the API to the log's storage.
	Log string
	// LogGone makes the run a GitHub Actions job whose log the code host no longer has.
	LogGone bool
	// Waiting is a workflow run held before it starts (a concurrency group, an approval): it
	// has no check run yet.
	Waiting bool
	id      int64
}

// Review is a scripted review.
type Review struct {
	User, State, CommitSHA string
	Body                   string
	Comments               []LineComment
}

// LineComment is a comment of a review on a file of the diff.
type LineComment struct {
	Path, DiffHunk, Body string
}

// PR is a pull request of the twin.
type PR struct {
	Repo      string
	Number    int
	Title     string
	Body      string
	Head      string // branch
	Base      string
	HeadSHA   string
	Draft     bool
	State     string // open or closed
	Merged    bool
	MergedBy  string // login of the person who merged, empty when unknown
	mergeSHA  string // the commit a real merge wrote
	Labels    []string
	Reviewers []string
	Comments  []string // bodies of the conversation comments, oldest first
	// Conflicting makes the twin report mergeable_state "dirty", as GitHub does for a head that
	// conflicts with the base branch.
	Conflicting bool
}

type status struct{ Context, State, Description string }

// Server is the twin. Create it with New (a test) or NewServer (a process) and read its URL.
type Server struct {
	URL   string
	Token string

	// GitRoot, when set, is a folder of bare repositories at <owner>/<repo>.git that the twin
	// serves over Git smart HTTP at /<owner>/<repo>.git. Heads then come from those
	// repositories, and a merge or PushHead writes real commits in them (see Seed).
	GitRoot string

	// AutoCI, when set, names a check that every commit without scripted checks passes at once,
	// as a repository whose CI always succeeds. The process twin sets it (nobody scripts it).
	AutoCI string

	// HeadOf, when set, tells the twin where a branch really points, as GitHub knows it from
	// the pushed commits. Without it the head is the one the twin made up.
	HeadOf func(repo, branch string) string

	mu           sync.Mutex
	handler      http.Handler
	prs          map[string]*PR // "repo#n"
	next         int
	checks       map[string][]Check // "repo@sha"
	logCalls     int
	lastCheckID  int64
	statuses     map[string][]status
	reviews      map[string][]Review // "repo#n"
	noChecks     bool
	noActions    bool
	checkLimit   *Refusal
	noComments   map[int]bool // review id; 0 fails every review
	commentCalls int
	noReady      bool
	noClose      bool                    // FailClose: the state change of a pull request is refused
	history      map[string][]HistoryRun // repo -> scripted workflow runs
	defaultBr    map[string]string       // repo -> default branch
	faults       []Fault                 // Inject: armed, not fired yet
	fired        []Fault
	calls        map[string]int // route -> calls
	okCalls      map[string]int // route -> calls answered with a 2xx
}

// New starts a twin on a test server that wants the bearer token.
func New(t *testing.T, token string) *Server {
	t.Helper()
	s := NewServer(token)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// NewServer makes a twin that is not listening yet: serve Handler. It wants the bearer token on
// the REST routes and the same token as the password of basic authentication on Git routes.
func NewServer(token string) *Server {
	s := &Server{Token: token, prs: map[string]*PR{}, checks: map[string][]Check{}, statuses: map[string][]status{}, reviews: map[string][]Review{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /repos/{owner}/{repo}/pulls", s.open)
	mux.HandleFunc("GET /repos/{owner}/{repo}/pulls", s.list)
	mux.HandleFunc("GET /repos/{owner}/{repo}/pulls/{n}", s.get)
	mux.HandleFunc("PUT /repos/{owner}/{repo}/pulls/{n}/merge", s.merge)
	mux.HandleFunc("POST /repos/{owner}/{repo}/pulls/{n}/requested_reviewers", s.reviewers)
	mux.HandleFunc("GET /repos/{owner}/{repo}/pulls/{n}/reviews", s.listReviews)
	mux.HandleFunc("GET /repos/{owner}/{repo}/pulls/{n}/reviews/{id}/comments", s.reviewComments)
	mux.HandleFunc("POST /repos/{owner}/{repo}/issues/{n}/labels", s.labels)
	mux.HandleFunc("POST /repos/{owner}/{repo}/issues/{n}/comments", s.comment)
	mux.HandleFunc("PATCH /repos/{owner}/{repo}/pulls/{n}", s.update)
	mux.HandleFunc("POST /repos/{owner}/{repo}/statuses/{sha}", s.setStatus)
	mux.HandleFunc("GET /repos/{owner}/{repo}/commits/{sha}/check-runs", s.checkRuns)
	mux.HandleFunc("GET /repos/{owner}/{repo}/check-runs/{id}/annotations", s.annotations)
	mux.HandleFunc("GET /repos/{owner}/{repo}/actions/jobs/{id}/logs", s.jobLogs)
	mux.HandleFunc("GET /repos/{owner}/{repo}/commits/{sha}/status", s.combined)
	mux.HandleFunc("GET /repos/{owner}/{repo}/actions/runs", s.workflowRuns)
	mux.HandleFunc("GET /repos/{owner}/{repo}/actions/runs/{id}/jobs", s.runJobs)
	mux.HandleFunc("GET /repos/{owner}/{repo}", s.repoDoc)
	mux.HandleFunc("POST /graphql", s.graphql)
	s.handler = s.logStorage(s.route(s.auth(s.faulty(mux))))
	return s
}

// Handler serves the REST subset and, with GitRoot, Git smart HTTP.
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+s.Token {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func key(repo string, n int) string { return repo + "#" + strconv.Itoa(n) }

func sha(seed string) string {
	h := sha1.Sum([]byte(seed)) //nolint:gosec // G401: fake commit ids
	return hex.EncodeToString(h[:])
}

// reply encodes v first: a twin that cannot encode its answer fails loudly, as GitHub would.
func reply(w http.ResponseWriter, code int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(append(body, '\n'))
}

func (s *Server) pr(r *http.Request) (*PR, bool) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		return nil, false
	}
	p, ok := s.prs[key(r.PathValue("owner")+"/"+r.PathValue("repo"), n)]
	return p, ok
}

// head is the commit the pull request points at; the caller holds the lock.
func (s *Server) head(p *PR) string {
	if s.HeadOf != nil {
		if h := s.HeadOf(p.Repo, p.Head); h != "" {
			return h
		}
	}
	if h := s.branchHead(p.Repo, p.Head); h != "" {
		return h
	}
	return p.HeadSHA
}

// mergeSHA is the squash commit the twin reports for a merged pull request; the merge endpoint
// returns the same value.
func mergeSHA(p *PR) string {
	if !p.Merged {
		return ""
	}
	if p.mergeSHA != "" {
		return p.mergeSHA
	}
	return sha(p.Head + "merge")
}

// mergedBy is the merger as GitHub shows it: null until someone known merged.
func mergedBy(p *PR) any {
	if !p.Merged || p.MergedBy == "" {
		return nil
	}
	return map[string]string{"login": p.MergedBy}
}

// mergeableState is GitHub's answer for an open pull request: draft for a draft, as GitHub
// may answer even when it conflicts, dirty on a conflict, else clean. The mergeable field says
// whether it conflicts in every case.
func mergeableState(p *PR) string {
	switch {
	case p.Draft:
		return "draft"
	case p.Conflicting:
		return "dirty"
	}
	return "clean"
}

func (s *Server) prDoc(p *PR) map[string]any {
	return map[string]any{
		"number": p.Number, "state": p.State, "draft": p.Draft, "merged": p.Merged,
		"merge_commit_sha": mergeSHA(p), "merged_by": mergedBy(p),
		"html_url": fmt.Sprintf("https://github.test/%s/pull/%d", p.Repo, p.Number),
		"node_id":  "PR_" + key(p.Repo, p.Number), "head": map[string]string{"sha": s.head(p)},
		"mergeable_state": mergeableState(p), "mergeable": !p.Conflicting,
	}
}

func (s *Server) open(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title, Body, Head, Base string
		Draft                   bool
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.Head == "" || in.Base == "" {
		reply(w, http.StatusUnprocessableEntity, map[string]string{"message": "Validation Failed"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	repo := r.PathValue("owner") + "/" + r.PathValue("repo")
	for _, p := range s.prs {
		if p.Repo == repo && p.Head == in.Head && p.State == "open" { // GitHub refuses a second open pull request for a branch
			reply(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed", "errors": []map[string]string{{"message": "A pull request already exists for " + r.PathValue("owner") + ":" + in.Head + "."}}})
			return
		}
	}
	s.next++
	p := &PR{Repo: repo, Number: s.next, Title: in.Title, Body: in.Body, Head: in.Head, Base: in.Base, Draft: in.Draft, State: "open", HeadSHA: sha(in.Head + "0")}
	s.prs[key(repo, p.Number)] = p
	reply(w, http.StatusCreated, s.prDoc(p))
}

// list answers the open pull requests of a repository, filtered by `head` ("owner:branch") and
// `base`, as far as the factory asks.
func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	repo := r.PathValue("owner") + "/" + r.PathValue("repo")
	q := r.URL.Query()
	out := []map[string]any{}
	for _, p := range s.prs {
		if p.Repo != repo || p.State != "open" {
			continue
		}
		if h := q.Get("head"); h != "" && h != r.PathValue("owner")+":"+p.Head {
			continue
		}
		if b := q.Get("base"); b != "" && b != p.Base {
			continue
		}
		out = append(out, s.prDoc(p))
	}
	reply(w, http.StatusOK, out)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pr(r)
	if !ok {
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	reply(w, http.StatusOK, s.prDoc(p))
}

func (s *Server) merge(w http.ResponseWriter, r *http.Request) {
	var in struct{ SHA string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		reply(w, http.StatusBadRequest, map[string]string{"message": "Problems parsing JSON"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pr(r)
	switch {
	case !ok:
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
	case p.Merged || in.SHA != s.head(p):
		reply(w, http.StatusConflict, map[string]string{"message": "Head branch was modified. Review and try the merge again."})
	default:
		if err := s.markMerged(p, ""); err != nil {
			reply(w, http.StatusMethodNotAllowed, map[string]string{"message": "Pull Request is not mergeable: " + err.Error()})
			return
		}
		reply(w, http.StatusOK, map[string]any{"sha": mergeSHA(p), "merged": true})
	}
}

func (s *Server) reviewers(w http.ResponseWriter, r *http.Request) {
	var in struct{ Reviewers []string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pr(r)
	if !ok {
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	for _, u := range in.Reviewers { // a requested reviewer is listed once
		if !slices.Contains(p.Reviewers, u) {
			p.Reviewers = append(p.Reviewers, u)
		}
	}
	reply(w, http.StatusCreated, s.prDoc(p))
}

func (s *Server) labels(w http.ResponseWriter, r *http.Request) {
	var in struct{ Labels []string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pr(r)
	if !ok {
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	for _, l := range in.Labels { // a label is on a pull request once
		if !slices.Contains(p.Labels, l) {
			p.Labels = append(p.Labels, l)
		}
	}
	reply(w, http.StatusOK, in.Labels)
}

func (s *Server) comment(w http.ResponseWriter, r *http.Request) {
	var in struct{ Body string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pr(r)
	if !ok {
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	p.Comments = append(p.Comments, in.Body)
	reply(w, http.StatusCreated, map[string]string{"body": in.Body})
}

// update changes the state of a pull request; GitHub refuses to reopen a merged one.
func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	var in struct{ State string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pr(r)
	if !ok {
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	if in.State == "open" || in.State == "closed" {
		if s.noClose {
			reply(w, http.StatusForbidden, map[string]string{"message": "Resource not accessible by integration"})
			return
		}
		if p.Merged {
			reply(w, http.StatusUnprocessableEntity, map[string]string{"message": "merged pull requests cannot change state"})
			return
		}
		p.State = in.State
	}
	reply(w, http.StatusOK, s.prDoc(p))
}

func (s *Server) setStatus(w http.ResponseWriter, r *http.Request) {
	var in struct{ State, Context, Description string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	k := r.PathValue("owner") + "/" + r.PathValue("repo") + "@" + r.PathValue("sha")
	list := s.statuses[k]
	for i := range list { // a context keeps only its latest state, like the real host
		if list[i].Context == in.Context {
			list[i] = status{in.Context, in.State, in.Description}
			reply(w, http.StatusCreated, in)
			return
		}
	}
	s.statuses[k] = append(list, status{in.Context, in.State, in.Description})
	reply(w, http.StatusCreated, in)
}

func (s *Server) checkRuns(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checkLimit != nil {
		for k, v := range s.checkLimit.Header {
			w.Header().Set(k, v)
		}
		reply(w, http.StatusForbidden, map[string]string{"message": s.checkLimit.Message})
		return
	}
	if s.noChecks {
		reply(w, http.StatusForbidden, map[string]string{"message": "Resource not accessible by personal access token"})
		return
	}
	runs := []map[string]any{}
	for i, c := range s.checksOn(r.PathValue("owner") + "/" + r.PathValue("repo") + "@" + r.PathValue("sha")) {
		if c.Waiting {
			continue
		}
		doc := map[string]any{
			"id": c.id, "name": c.Name, "status": c.Status, "conclusion": c.Conclusion, "check_suite": map[string]int{"id": i + 1},
			"output": map[string]string{"title": c.Name + " failed", "summary": c.Summary},
		}
		if c.Log != "" || c.LogGone {
			doc["app"] = map[string]any{"id": 15368, "slug": "github-actions"}
		}
		runs = append(runs, doc)
	}
	reply(w, http.StatusOK, map[string]any{"total_count": len(runs), "check_runs": pageOf(r, runs)})
}

// checksOn are the scripted checks of "repo@sha", or the one automatic check; the caller holds
// the lock.
func (s *Server) checksOn(key string) []Check {
	if list, ok := s.checks[key]; ok || s.AutoCI == "" {
		return list
	}
	return []Check{{Name: s.AutoCI, Status: "completed", Conclusion: "success"}}
}

// ForbidChecks makes the twin answer as GitHub does to a fine-grained token: no check runs,
// only workflow runs, which then carry the scripted checks.
func (s *Server) ForbidChecks() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noChecks = true
}

// Refusal is a scripted 403 answer.
type Refusal struct {
	Message string
	Header  map[string]string
}

// LimitChecks refuses the list of check runs the way a rate limit does.
func (s *Server) LimitChecks(r Refusal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checkLimit = &r
}

// ForbidActions refuses the list of workflow runs, as a rate limit or a missing permission
// does.
func (s *Server) ForbidActions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noActions = true
}

// workflowRuns lists the scripted checks newest first; a name is one workflow.
func (s *Server) workflowRuns(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.noActions {
		reply(w, http.StatusForbidden, map[string]string{"message": "API rate limit exceeded"})
		return
	}
	if r.URL.Query().Get("head_sha") == "" {
		s.historyRuns(w, r)
		return
	}
	runs := []map[string]any{}
	ids := map[string]int{}
	for i, c := range s.checksOn(r.PathValue("owner") + "/" + r.PathValue("repo") + "@" + r.URL.Query().Get("head_sha")) {
		if _, ok := ids[c.Name]; !ok {
			ids[c.Name] = len(ids) + 1
		}
		head := 1
		if c.Fork {
			head = 2
		}
		doc := map[string]any{
			"name": c.Name, "status": c.Status, "conclusion": c.Conclusion, "workflow_id": ids[c.Name], "event": "pull_request",
			"check_suite_id": i + 1, "repository": map[string]int{"id": 1}, "head_repository": map[string]int{"id": head},
		}
		if c.Deleted {
			doc["head_repository"] = nil
		}
		runs = append(runs, doc)
	}
	reply(w, http.StatusOK, map[string]any{"workflow_runs": pageOf(r, runs)})
}

func (s *Server) combined(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := []map[string]string{}
	for _, st := range s.statuses[r.PathValue("owner")+"/"+r.PathValue("repo")+"@"+r.PathValue("sha")] {
		list = append(list, map[string]string{"context": st.Context, "state": st.State})
	}
	reply(w, http.StatusOK, map[string]any{"statuses": list})
}

func (s *Server) listReviews(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]any{}
	for i, rv := range s.reviews[r.PathValue("owner")+"/"+r.PathValue("repo")+"#"+r.PathValue("n")] {
		out = append(out, map[string]any{
			"id": i + 1, "user": map[string]string{"login": rv.User}, "state": strings.ToUpper(rv.State),
			"commit_id": rv.CommitSHA, "body": rv.Body,
		})
	}
	reply(w, http.StatusOK, pageOf(r, out))
}

// pageOf pages a list as the code host does: per_page items of the 1-based page.
func pageOf[T any](r *http.Request, list []T) []T {
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if size <= 0 || page <= 0 {
		return list
	}
	from := min((page-1)*size, len(list))
	return list[from:min(from+size, len(list))]
}

// FailLineComments makes the requests for the line comments of the reviews with these ids
// fail; the id 0 stands for every review. Without ids the requests work again.
func (s *Server) FailLineComments(ids ...int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noComments = map[int]bool{}
	for _, id := range ids {
		s.noComments[id] = true
	}
}

// FailClose makes the twin refuse to change a pull request's state, as GitHub does without the
// right to.
func (s *Server) FailClose(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noClose = fail
}

// FailMarkReady makes taking a pull request out of draft fail until it is called with false.
func (s *Server) FailMarkReady(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noReady = fail
}

// LineCommentCalls counts the requests for line comments.
func (s *Server) LineCommentCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commentCalls
}

// reviewComments lists the line comments of one review; its id is its position, from 1.
func (s *Server) reviewComments(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reviews := s.reviews[r.PathValue("owner")+"/"+r.PathValue("repo")+"#"+r.PathValue("n")]
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 || id > len(reviews) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	s.commentCalls++
	if s.noComments[0] || s.noComments[id] {
		http.Error(w, `{"message":"Server Error"}`, http.StatusInternalServerError)
		return
	}
	out := []map[string]string{}
	for _, c := range reviews[id-1].Comments {
		out = append(out, map[string]string{"path": c.Path, "diff_hunk": c.DiffHunk, "body": c.Body})
	}
	reply(w, http.StatusOK, pageOf(r, out))
}

// graphql understands only markPullRequestReadyForReview.
func (s *Server) graphql(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Query     string
		Variables map[string]string
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	id := strings.TrimPrefix(in.Variables["id"], "PR_")
	p, ok := s.prs[id]
	if !strings.Contains(in.Query, "markPullRequestReadyForReview") || !ok || s.noReady {
		reply(w, http.StatusOK, map[string]any{"errors": []map[string]string{{"message": "unsupported or unknown pull request"}}})
		return
	}
	p.Draft = false
	reply(w, http.StatusOK, map[string]any{"data": map[string]any{}})
}

// PR returns a copy of a pull request, for assertions.
func (s *Server) PR(repo string, n int) (PR, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.prs[key(repo, n)]
	if !ok {
		return PR{}, false
	}
	cp := *p
	cp.Comments = slices.Clone(p.Comments)
	return cp, true
}

// Status returns the state of a status context on a commit ("" when none).
func (s *Server) Status(repo, commit, context string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.statuses[repo+"@"+commit] {
		if st.Context == context {
			return st.State
		}
	}
	return ""
}

// SetChecks scripts the check runs of a commit.
func (s *Server) SetChecks(repo, commit string, checks ...Check) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A copy: a test may hand the same slice to several servers.
	checks = slices.Clone(checks)
	for i := range checks {
		s.lastCheckID++
		checks[i].id = s.lastCheckID
	}
	s.checks[repo+"@"+commit] = checks
}

// annotations answers the messages of one check run, by the id the twin gave it.
func (s *Server) annotations(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]any{}
	for _, list := range s.checks {
		for _, c := range list {
			if strconv.FormatInt(c.id, 10) != r.PathValue("id") {
				continue
			}
			for _, a := range c.Annotations {
				out = append(out, map[string]any{"path": "x.go", "start_line": 1, "message": a, "annotation_level": "failure"})
			}
			if c.HostNote != "" {
				out = append(out, map[string]any{"path": ".github", "message": c.HostNote, "annotation_level": "failure"})
			}
		}
	}
	reply(w, http.StatusOK, out)
}

// logPath is where the twin keeps job logs, outside the API and its token, as the code host's
// log storage is.
const logPath = "/_job-logs/"

// jobLogs answers a job's log with a redirect to its storage, as the code host does.
func (s *Server) jobLogs(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logCalls++
	if s.findLog(r.PathValue("id")) == nil { // a log that is gone answers as the code host does
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	// The storage is another host, as for the code host: the same port under another name.
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	target := strings.Replace(s.URL, "127.0.0.1", storageHost, 1) + logPath + strconv.FormatInt(id, 10)
	http.Redirect(w, r, target, http.StatusFound)
}

// storageHost names the twin's log storage, so a client treats it as another host.
const storageHost = "localhost"

// logStorage serves a stored job log, which needs no token; it refuses any request that
// carries one, since the code host's token must not leave the API. A redirect that stays on
// the API's host keeps the token, so it fails here too.
func (s *Server) logStorage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutPrefix(r.URL.Path, logPath)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		c := s.findLog(id)
		switch {
		case c == nil:
			http.NotFound(w, r)
		case r.Header.Get("Authorization") != "":
			http.Error(w, "a token reached the log storage", http.StatusBadRequest)
		default:
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(c.Log))
		}
	})
}

// findLog is the scripted check with a log and this id; the caller holds the lock.
func (s *Server) findLog(id string) *Check {
	for _, list := range s.checks {
		for i := range list {
			if list[i].Log != "" && strconv.FormatInt(list[i].id, 10) == id {
				return &list[i]
			}
		}
	}
	return nil
}

// LogCalls counts the requests for a job log the API answered.
func (s *Server) LogCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logCalls
}

// SetStatus scripts a commit status from another system, such as an external CI.
func (s *Server) SetStatus(repo, commit, context, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statuses[repo+"@"+commit] = append(s.statuses[repo+"@"+commit], status{Context: context, State: state})
}

// AddReview scripts a review on a pull request.
func (s *Server) AddReview(repo string, n int, rv Review) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reviews[key(repo, n)] = append(s.reviews[key(repo, n)], rv)
}

// Merge marks a pull request merged, as the team would do in the `team` profile.
func (s *Server) Merge(repo string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.prs[key(repo, n)]; ok {
		if s.markMerged(p, "") != nil { // scripted by a test: the merge happens even when Git cannot do it
			p.Merged, p.State = true, "closed"
		}
	}
}

// MergeAs marks a pull request merged by login, as a person pressing Merge on GitHub.
func (s *Server) MergeAs(repo string, n int, login string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.prs[key(repo, n)]; ok {
		if s.markMerged(p, login) != nil {
			p.Merged, p.State, p.MergedBy = true, "closed", login
		}
	}
}

// SetState sets an unmerged pull request open or closed, as a person on GitHub would.
func (s *Server) SetState(repo string, n int, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.prs[key(repo, n)]; ok && !p.Merged {
		p.State = state
	}
}

// SetConflicting marks a pull request as conflicting with its base branch, or clears it, as
// GitHub does after the base branch moved.
func (s *Server) SetConflicting(repo string, n int, conflicting bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.prs[key(repo, n)]; ok {
		p.Conflicting = conflicting
	}
}

// Close closes a pull request without merging.
func (s *Server) Close(repo string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.prs[key(repo, n)]; ok {
		p.State = "closed"
	}
}

// PushHead gives a pull request a new head commit, as a new push to its branch would.
func (s *Server) PushHead(repo string, n int, seed string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.prs[key(repo, n)]
	if !ok {
		return ""
	}
	if h := s.commitOn(p.Repo, p.Head, seed); h != "" {
		return h
	}
	p.HeadSHA = sha(p.Head + seed)
	return p.HeadSHA
}
