package dispatch_test

import (
	"fmt"
	"math/rand/v2"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"go.yaml.in/yaml/v3"

	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/jobserver"
	"github.com/ilyachakun/nightshift/internal/control/routing"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// faultKinds are the faults a seed picks from, by seed modulo their count, so every few seeds
// cover each kind: the code host drops a call (before or after it acted), a push is refused, a
// worker dies holding a job (its lease runs out and the sweep requeues it, or fails it on the
// last attempt), or a job stops on a provider limit or its budget.
var faultKinds = []string{"github", "github_lost", "push", "worker_dies", "limit"}

// faultPlan is what one seed injects into one scenario.
type faultPlan struct {
	Seed     uint64
	Scenario string
	Kind     string
	Route    string // github kinds: the twin route that fails
	N        int    // the call (github) or push that fails, from 1
	Role     string // worker_dies and limit: the role whose job is hit
	Deaths   int    // worker_dies: how many leases in a row expire (3 fails the job)
	Exit     string // limit: rate_limit or budget
}

func (p faultPlan) String() string {
	type plain faultPlan // without this method, so %+v does not recurse
	return fmt.Sprintf("%+v (replay: NIGHTSHIFT_FAULT_SEED=%d)", plain(p), p.Seed)
}

// planFor derives a plan from a seed with its own source: no wall clock decides anything.
func planFor(seed uint64) faultPlan {
	rng := rand.New(rand.NewPCG(seed, 0x6e73)) //nolint:gosec // G404: a replayable test seed, not a secret
	pick := func(xs ...string) string { return xs[rng.IntN(len(xs))] }
	p := faultPlan{Seed: seed, Kind: faultKinds[seed%uint64(len(faultKinds))], Scenario: pick("happy-path", "changes-requested")}
	switch p.Kind {
	case "github", "github_lost":
		p.Route, p.N = pick(fake.RouteOpenPR, fake.RouteGetPR, fake.RouteChecks, fake.RouteMerge), 1+rng.IntN(2)
	case "push":
		p.N = 1
	case "worker_dies":
		p.Role, p.Deaths = pick("lead", "builder", "verifier"), 1+rng.IntN(3)
	case "limit":
		p.Role, p.Exit = pick("lead", "builder", "verifier"), pick("rate_limit", "budget")
	}
	return p
}

// faultOutcome is how a faulted run ended.
type faultOutcome struct {
	plan                      faultPlan
	fired, reached, escalated bool
}

// TestScenariosWithFaults replays scenarios with one seeded fault each (plan item X2, prior art
// "Antithesis"). Always: the task reaches the scenario's final state, or it is escalated with a
// Decision needed card, or a job of it is queued or running, or Lead's blocker card waits for the
// owner; a provider limit parks the role until its reset; never a second pull request or a second
// merge, and a released task's pull request is merged. Sometimes, over the run's seeds: every fault kind fired, a faulted run still
// reached the final state, and one was escalated; a `sometimes` that never happened fails.
//
// Replay one seed: NIGHTSHIFT_FAULT_SEED=<n>; widen to seeds 1..n: NIGHTSHIFT_FAULT_SEEDS=<n>.
func TestScenariosWithFaults(t *testing.T) {
	seeds, replay := faultSeeds()
	var mu sync.Mutex
	var outcomes []faultOutcome
	t.Run("seeds", func(t *testing.T) {
		for _, seed := range seeds {
			p := planFor(seed)
			t.Run("seed="+strconv.FormatUint(seed, 10), func(t *testing.T) {
				// pgtest.Start runs the seeds in parallel.
				t.Cleanup(func() {
					if t.Failed() {
						t.Logf("fault plan: %s", p)
					}
				})
				o := playWithFault(t, p)
				mu.Lock()
				outcomes = append(outcomes, o)
				mu.Unlock()
			})
		}
	})
	// Without Postgres every seed skips (pgtest), and nothing can be said about the run.
	if len(outcomes) < len(seeds) && !t.Failed() {
		t.Skipf("%d of %d seeds ran: the sometimes checks need them all", len(outcomes), len(seeds))
	}
	if !t.Failed() && !replay {
		checkSometimes(t, seeds, outcomes)
	}
}

// faultSeeds are the default seeds, seeds 1..NIGHTSHIFT_FAULT_SEEDS, or the one seed
// NIGHTSHIFT_FAULT_SEED replays (replay true).
func faultSeeds() (seeds []uint64, replay bool) {
	if s, err := strconv.ParseUint(os.Getenv("NIGHTSHIFT_FAULT_SEED"), 10, 64); err == nil { //nolint:forbidigo // the replay knob of this test
		return []uint64{s}, true
	}
	if n, err := strconv.ParseUint(os.Getenv("NIGHTSHIFT_FAULT_SEEDS"), 10, 64); err == nil { //nolint:forbidigo // the widening knob of this test
		for s := uint64(1); s <= n; s++ {
			seeds = append(seeds, s)
		}
		return seeds, false
	}
	// 1..15 fire every kind; 34 and 63 end in an escalation (a budget, a third dead worker).
	return []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 34, 63}, false
}

// checkSometimes fails when a state the faults claim to reach never happened in the run.
func checkSometimes(t *testing.T, seeds []uint64, outcomes []faultOutcome) {
	t.Helper()
	fired, reached, escalated := map[string]bool{}, false, false
	for _, o := range outcomes {
		if o.fired {
			fired[o.plan.Kind] = true
			reached = reached || o.reached
			escalated = escalated || o.escalated
		}
	}
	for _, k := range faultKinds {
		if !fired[k] {
			t.Errorf("sometimes: no seed of %v fired a %s fault", seeds, k)
		}
	}
	if !reached || !escalated {
		t.Errorf("sometimes: over seeds %v a faulted run reached the final state %v, was escalated %v; want both", seeds, reached, escalated)
	}
}

// playWithFault replays p's scenario with its fault and checks the always assertions.
func playWithFault(t *testing.T, p faultPlan) faultOutcome {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(scenarioDir, p.Scenario+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var sc struct {
		Given struct {
			ReviewMode string `yaml:"review_mode"`
		} `yaml:"given"`
		Steps []map[string]yaml.Node `yaml:"steps"`
	}
	if err := yaml.Unmarshal(raw, &sc); err != nil {
		t.Fatal(err)
	}
	r, rec := leadRig(t)
	r.withGate(config.Review{Mode: sc.Given.ReviewMode}, "solo")
	r.withVerifier()
	r.tickErr = func(err error) { r.failed = true; t.Logf("tick error (the ticker retries): %v", err) }
	firedNow := r.arm(t, p)
	o := faultOutcome{plan: p}
	want := r.playFaulted(t, p, sc.Steps, &o)
	r.settle()
	if firedNow != nil {
		o.fired = firedNow()
	}
	o.reached = r.task.State == want
	o.escalated = r.task.State == "escalated"
	t.Logf("outcome: fired %v, state %s (want %s), %s", o.fired, r.task.State, want, p)
	r.assertNotStuck(t, rec, o)
	return o
}

// arm injects a code host or push fault before the scenario starts and returns whether it fired.
func (r *rig) arm(t *testing.T, p faultPlan) func() bool {
	t.Helper()
	switch p.Kind {
	case "github", "github_lost":
		r.twin.Inject(fake.Fault{Route: p.Route, N: p.N, Lost: p.Kind == "github_lost"})
		return func() bool { return len(r.twin.Fired()) > 0 }
	case "push":
		// The upstream refuses the Nth push, as a code host with a transient error does.
		hook := fmt.Sprintf("#!/bin/sh\nn=$(cat fault-n 2>/dev/null || echo %d); echo $((n-1)) > fault-n\n"+
			"if [ \"$n\" -eq 1 ]; then touch fault-fired; echo 'remote: internal error' >&2; exit 1; fi\n", p.N)
		if err := os.WriteFile(filepath.Join(r.up, ".git", "hooks", "pre-receive"), []byte(hook), 0o700); err != nil { //nolint:gosec // G306: a hook must be executable
			t.Fatal(err)
		}
		return func() bool { _, err := os.Stat(filepath.Join(r.up, ".git", "fault-fired")); return err == nil }
	}
	return nil
}

// playFaulted plays the steps until they end or the task leaves the script (escalated, or
// waiting for the owner), and returns the state the last expect step names.
func (r *rig) playFaulted(t *testing.T, p faultPlan, steps []map[string]yaml.Node, o *faultOutcome) (want string) {
	t.Helper()
	for i, step := range steps {
		for kind, node := range step {
			r.retryFailedTick()
			if r.task.State == "escalated" {
				return want
			}
			name := fmt.Sprintf("step %d (%s)", i+1, kind)
			switch {
			case kind == "expect":
				want = stepField(t, node).State
				r.settle()
			case kind == "agent" && !o.fired && stepField(t, node).Role == p.Role:
				o.fired = r.hitJob(t, p)
				r.advance()
				r.advance()
				if !r.hasOpenJob(t, p.Role) {
					return want // escalated or waiting for the owner: the script cannot go on
				}
				r.play(t, name, kind, node)
			default:
				r.play(t, name, kind, node)
			}
		}
	}
	return want
}

// settle ticks until the state rests for a tick without an error, at most 10 ticks.
func (r *rig) settle() {
	r.t.Helper()
	for range 10 {
		before := r.task.State
		r.failed = false
		r.advance()
		if r.task.State == before && !r.failed {
			return
		}
	}
}

// stepField reads the state of an expect step or the role of an agent step.
func stepField(t *testing.T, node yaml.Node) (f struct{ State, Role string }) {
	t.Helper()
	if err := node.Decode(&f); err != nil {
		t.Fatal(err)
	}
	return f
}

// retryFailedTick runs a tick that failed again, at most three times, as the ticker does.
func (r *rig) retryFailedTick() {
	r.t.Helper()
	for range 3 {
		if !r.failed {
			return
		}
		r.failed = false
		r.advance()
	}
}

// hitJob plays a worker that dies with the newest job of p.Role or ends it on a limit. It says
// whether there was a job to hit.
func (r *rig) hitJob(t *testing.T, p faultPlan) bool {
	t.Helper()
	r.advance() // the role's job is queued
	jobs, err := r.q.ListTaskJobs(t.Context(), bookdb.ListTaskJobsParams{TaskID: r.task.ID, Role: p.Role})
	if err != nil || len(jobs) == 0 || jobs[len(jobs)-1].State != "queued" {
		return false
	}
	if p.Kind == "limit" {
		r.stopOnLimit(t, p, jobs[len(jobs)-1].ID)
	} else {
		r.killWorkers(t, p.Deaths, jobs[len(jobs)-1].ID)
	}
	return true
}

// stopOnLimit ends a job on a provider limit or its budget.
func (r *rig) stopOnLimit(t *testing.T, p faultPlan, id int64) {
	t.Helper()
	ctx := t.Context()
	if _, err := r.c.Pool.Exec(ctx, `UPDATE book.jobs SET state = 'failed', exit_reason = $2, finished_at = now() WHERE id = $1`, id, p.Exit); err != nil {
		t.Fatal(err)
	}
	if p.Exit != "rate_limit" {
		return
	}
	// Always: the book holds the limit, so the task waits for its reset; then the reset passes.
	choice, err := r.c.Router.Choose(ctx, p.Role)
	if err != nil || choice.Decision != routing.Park || !choice.Until.After(time.Now()) {
		t.Fatalf("always: after a provider limit the router does not wait for its reset: %+v, %v", choice, err)
	}
	r.advance() // the limited job is closed; no new one while the limit holds
	if r.hasOpenJob(t, p.Role) {
		t.Fatal("always: a job was queued for a provider at its limit")
	}
	r.c.Router.Now = func() time.Time { return choice.Until.Add(time.Minute) }
}

// killWorkers lets deaths workers in a row claim the job through the jobs API and die: no
// heartbeat, and the expiry sweep every claim runs first requeues the job, or fails it on its
// last attempt.
func (r *rig) killWorkers(t *testing.T, deaths int, id int64) {
	t.Helper()
	ctx := t.Context()
	const workerToken = "worker-fixture"
	server := &jobserver.Server{Pool: r.c.Pool, WorkerTokenSHA256: jobserver.HashToken(workerToken)}
	api := httptest.NewServer(server.Handler())
	defer api.Close()
	client := &jobsapi.Client{BaseURL: api.URL, WorkerToken: workerToken, HTTP: api.Client()}
	later := pgtype.Timestamptz{Time: time.Now().Add(24 * time.Hour), Valid: true} // past every lease these claims take
	for range deaths {
		claim, err := client.Claim(ctx, "doomed", 0)
		if err != nil || claim.JobID != strconv.FormatInt(id, 10) {
			t.Fatalf("claim: got job %q, err %v", claim.JobID, err)
		}
		if _, err := r.q.RequeueExpiredJobs(ctx, bookdb.RequeueExpiredJobsParams{Now: later, MaxAttempts: 3}); err != nil {
			t.Fatal(err)
		}
		if _, err := r.q.FailExpiredJobs(ctx, bookdb.FailExpiredJobsParams{Now: later, MaxAttempts: 3}); err != nil {
			t.Fatal(err)
		}
	}
}

// assertNotStuck checks the always assertions at the end of a faulted run.
func (r *rig) assertNotStuck(t *testing.T, rec *cardRecorder, o faultOutcome) {
	t.Helper()
	if _, dup := r.twin.PR("example/app", 2); dup || r.twin.Succeeded(fake.RouteOpenPR) > 1 || r.twin.Succeeded(fake.RouteMerge) > 1 {
		t.Fatalf("always: a side effect ran twice: %d pull requests opened, %d merges", r.twin.Succeeded(fake.RouteOpenPR), r.twin.Succeeded(fake.RouteMerge))
	}
	if r.task.State == "released" {
		if pr, _ := r.twin.PR("example/app", 1); !pr.Merged {
			t.Fatal("always: released without a merged pull request")
		}
	}
	if o.reached {
		return
	}
	if o.escalated {
		if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
			t.Fatal(err)
		}
		for _, c := range rec.cards {
			if strings.Contains(c.Text, "stopped and needs your decision") {
				return
			}
		}
		t.Fatal("always: escalated without a Decision needed card")
	}
	if r.hasOpenJob(t, "lead", "builder", "verifier") {
		return
	}
	if _, err := r.c.Outbox.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if last := rec.last(); r.task.State == "grilling" && last.Kind == chatapi.CardBlocker {
		return // Lead told the owner it could not answer and waits for a new message
	}
	t.Fatalf("always: the task rests in %s, not the scenario's final state, with no job queued and no card waiting for the owner", r.task.State)
}

// hasOpenJob reports whether a job of one of the roles is queued or running.
func (r *rig) hasOpenJob(t *testing.T, roles ...string) bool {
	t.Helper()
	for _, role := range roles {
		jobs, err := r.q.ListTaskJobs(t.Context(), bookdb.ListTaskJobsParams{TaskID: r.task.ID, Role: role})
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range jobs {
			if j.State == "queued" || j.State == "running" {
				return true
			}
		}
	}
	return false
}
