package summary

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// CI health (design section 27, ADR 0032, plan item CH2). The numbers come from the job history
// the book holds (periodic.CIHistory); the judge is a pure function over them, with no model.
// The thresholds are chosen, not measured: the shadow period is where they are tuned, and they
// stay constants in this one place.
const (
	// ciMinSamples is how many samples a series needs before anything about it is raised.
	ciMinSamples = 30
	// ciRecent is the window whose median is compared, and ciBaseline the samples before it.
	ciRecent   = 10
	ciBaseline = 30
	// ciConfirm is how many more samples a slow reading must survive to count.
	ciConfirm = 5
	// ciSlowRatio and ciSlowSeconds are how far over its baseline a median must be.
	ciSlowRatio   = 1.3
	ciSlowSeconds = 30.0
	// ciCeilingSeconds is how long a pull request may wait for its checks, median of the last 10.
	ciCeilingSeconds = 600.0
	// ciFlakyRuns is how many of a job's last 30 runs must show a failure followed by a pass.
	ciFlakyRuns = 3
	// ciHistory is how far back the series reach.
	ciHistory = 90 * 24 * time.Hour
	// CISignalEvent is the book event that records a signal once.
	CISignalEvent = "ci.signal"
	// ciNameLen bounds a workflow or job name in the text: it is the tenant's text, data only.
	ciNameLen = 60
)

// CIState is what the judge says about a series.
type CIState string

// The states of a series.
const (
	CILearning    CIState = "learning"
	CIOK          CIState = "ok"
	CISlow        CIState = "slow"
	CIOverCeiling CIState = "over_ceiling"
	CIFlaky       CIState = "flaky"
)

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	if n := len(s); n%2 == 0 {
		return (s[n/2-1] + s[n/2]) / 2
	}
	return s[len(s)/2]
}

func p90(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	i := (len(s)*9 + 9) / 10 // nearest rank
	return s[max(i, 1)-1]
}

// baseline is the samples before the last ciRecent ones, up to ciBaseline of them.
func baseline(xs []float64) []float64 {
	n := len(xs)
	return xs[max(0, n-ciRecent-ciBaseline) : n-ciRecent]
}

// slowAt says whether the last ciRecent samples of xs (oldest first) have a median at least 30%
// and 30 seconds over the median of the samples before them.
func slowAt(xs []float64) bool {
	if len(xs) < ciRecent {
		return false
	}
	base := baseline(xs)
	if len(base) < ciBaseline {
		return false
	}
	recent, before := median(xs[len(xs)-ciRecent:]), median(base)
	return recent >= before*ciSlowRatio && recent-before >= ciSlowSeconds
}

// JudgeSlow judges a series of durations in seconds, oldest first. Fewer than 30 samples is
// learning and raises nothing. A slow reading counts only when it still held ciConfirm samples
// ago, so a bad hour at the code host, which makes a few runs slow, does not. Up to 4 odd runs
// of 10 do not move the median at all.
func JudgeSlow(xs []float64) CIState {
	switch {
	case len(xs) < ciMinSamples:
		return CILearning
	case slowAt(xs) && slowAt(xs[:len(xs)-ciConfirm]):
		return CISlow
	}
	return CIOK
}

// JudgeCeiling judges how long pull requests wait for their checks: over the ceiling when the
// median of the last 10 is above it. It catches a slow drift the moving baseline absorbs.
func JudgeCeiling(xs []float64) CIState {
	switch {
	case len(xs) < ciMinSamples:
		return CILearning
	case median(xs[len(xs)-ciRecent:]) > ciCeilingSeconds:
		return CIOverCeiling
	}
	return CIOK
}

// FlakyRuns counts the runs, among the last ones given, in which a job failed and then passed in
// a later attempt. Each run lists the conclusions of the job's attempts in order. A failure that
// a new commit fixed is another run and does not count.
func FlakyRuns(runs [][]string) int {
	n := 0
	for _, attempts := range runs {
		failedBefore := false
		for _, c := range attempts {
			if c == "failure" || c == "timed_out" {
				failedBefore = true
			} else if c == "success" && failedBefore {
				n++
				break
			}
		}
	}
	return n
}

// JudgeFlaky says flaky when FlakyRuns reaches 3 of the job's last 30 runs; a job with fewer than
// 30 runs is still learning.
func JudgeFlaky(runs [][]string) CIState {
	if len(runs) < ciMinSamples {
		return CILearning
	}
	if FlakyRuns(runs) >= ciFlakyRuns {
		return CIFlaky
	}
	return CIOK
}

// CISignal is a series the judge raised.
type CISignal struct {
	Key      string  `json:"key"`
	Repo     string  `json:"repo"`
	Workflow string  `json:"workflow"`
	Job      string  `json:"job,omitempty"` // empty for the pull request wait of the workflow
	Kind     string  `json:"kind"`          // pr or main
	State    CIState `json:"state"`
	Recent   float64 `json:"recent_seconds,omitempty"`
	Before   float64 `json:"before_seconds,omitempty"`
	Flaky    int     `json:"flaky_runs,omitempty"`
}

func signalKey(state CIState, repo, workflow, job, kind string) string {
	return strings.Join([]string{string(state), repo, workflow, job, kind}, "|")
}

// CIWait is a workflow's pull request wait.
type CIWait struct {
	Workflow string  `json:"workflow"`
	Median   float64 `json:"median_seconds"`
	P90      float64 `json:"p90_seconds"`
	Before   float64 `json:"before_seconds"` // median of the baseline, 0 when there is none
	State    CIState `json:"state"`
}

// CIJob is the slowest job of a repository's pull request runs.
type CIJob struct {
	Workflow string  `json:"workflow"`
	Job      string  `json:"job"`
	Median   float64 `json:"median_seconds"`
}

// CIRepo is one repository's CI health. Unknown is set, with a reason, when the factory could
// not read the repository: that is never "no runs".
type CIRepo struct {
	Repo    string   `json:"repo"`
	Unknown string   `json:"unknown,omitempty"`
	Runs    int64    `json:"runs"`
	Wait    *CIWait  `json:"wait,omitempty"`
	Slowest *CIJob   `json:"slowest,omitempty"`
	Flaky   []string `json:"flaky,omitempty"` // "workflow / job"
}

// Learning says the repository has too few runs to say anything.
func (r CIRepo) Learning() bool { return r.Unknown == "" && r.Runs < ciMinSamples }

// CIHealth is the tenant's CI numbers and what the judge raised: Signals now, New those first
// recorded in the window.
type CIHealth struct {
	Repos   []CIRepo   `json:"repos"`
	Signals []CISignal `json:"signals,omitempty"`
	New     []CISignal `json:"new_signals,omitempty"`
}

type seriesKey struct{ repo, workflow, job, kind string }

// BuildCI reads the tenant's CI health from the job history in the book: the numbers of each
// repository, the signals the judge raises now, and the signals recorded since the given time.
func BuildCI(ctx context.Context, pool *pgxpool.Pool, tenant string, since, now time.Time) (CIHealth, error) {
	q := bookdb.New(pool)
	from := pgtype.Timestamptz{Time: now.Add(-ciHistory), Valid: true}
	fail := func(err error) (CIHealth, error) { return CIHealth{}, fmt.Errorf("summary: ci: %w", err) }
	sources, err := q.CISources(ctx, tenant)
	if err != nil {
		return fail(err)
	}
	counts, err := q.CIRunCounts(ctx, bookdb.CIRunCountsParams{Tenant: tenant, Since: from})
	if err != nil {
		return fail(err)
	}
	samples, err := q.CIJobSamples(ctx, bookdb.CIJobSamplesParams{Tenant: tenant, Since: from})
	if err != nil {
		return fail(err)
	}
	waits, err := q.CIRunWaits(ctx, bookdb.CIRunWaitsParams{Tenant: tenant, Since: from})
	if err != nil {
		return fail(err)
	}
	attempts, err := q.CIJobAttempts(ctx, bookdb.CIJobAttemptsParams{Tenant: tenant, Since: from})
	if err != nil {
		return fail(err)
	}
	recorded, err := q.CISignalsSince(ctx, bookdb.CISignalsSinceParams{Tenant: tenant, Since: pgtype.Timestamptz{Time: since, Valid: true}})
	if err != nil {
		return fail(err)
	}

	bd := &ciBuilder{byRepo: map[string]*CIRepo{}}
	bd.addSources(sources)
	bd.addCounts(counts)
	bd.addJobs(samples)
	bd.addWaits(waits)
	bd.addFlaky(attempts)
	h := bd.health()
	for _, raw := range recorded {
		var s CISignal
		if json.Unmarshal(raw, &s) == nil && s.Key != "" {
			h.New = append(h.New, s)
		}
	}
	return h, nil
}

// clean makes a tenant's name safe to show: one line, no quote marks, bounded.
func clean(s string) string {
	s = strings.NewReplacer("`", "'", "*", "", "<", "", ">", "", "|", "/").Replace(s)
	return short(s, ciNameLen)
}

func seconds(v float64) string {
	if v < 90 {
		return fmt.Sprintf("%.0f s", v)
	}
	return fmt.Sprintf("%.1f min", v/60)
}

// Text is the signal as one plain sentence.
func (s CISignal) Text() string {
	name := "`" + clean(s.Repo) + "`, workflow `" + clean(s.Workflow) + "`"
	if s.Job != "" {
		name += ", job `" + clean(s.Job) + "`"
	}
	switch s.State { //nolint:exhaustive // learning and ok are never raised as signals
	case CISlow:
		return fmt.Sprintf("%s is slower: median %s over the last 10 runs, %s before.", name, seconds(s.Recent), seconds(s.Before))
	case CIOverCeiling:
		return fmt.Sprintf("%s: a pull request waits %s for its checks (median of 10), over the %s ceiling.", name, seconds(s.Recent), seconds(ciCeilingSeconds))
	case CIFlaky:
		return fmt.Sprintf("%s failed and then passed on the same commit in %d of its last 30 runs.", name, s.Flaky)
	}
	return name
}

// Lines are the lines of the status and the digest: with full, one per repository with its
// numbers (the weekly line); always, the signals first recorded in the window. Empty when there
// is nothing to say.
func (h CIHealth) Lines(full bool) []string {
	var out []string
	if full {
		for _, r := range h.Repos {
			out = append(out, r.line())
		}
	}
	for _, s := range h.New {
		out = append(out, "CI signal (shadow, no task opened): "+s.Text())
	}
	return out
}

func (r CIRepo) line() string {
	head := "CI `" + clean(r.Repo) + "`: "
	switch {
	case r.Unknown != "":
		return head + "unknown, the factory could not read its runs (" + r.Unknown + ")."
	case r.Learning():
		return fmt.Sprintf("%slearning, %d of %d runs.", head, r.Runs, ciMinSamples)
	}
	var parts []string
	if w := r.Wait; w != nil {
		p := fmt.Sprintf("pull request wait median %s, p90 %s", seconds(w.Median), seconds(w.P90))
		if w.Before > 0 {
			p += fmt.Sprintf(" (%+.0f%% against before)", (w.Median/w.Before-1)*100)
		}
		parts = append(parts, p)
	}
	if j := r.Slowest; j != nil {
		parts = append(parts, fmt.Sprintf("slowest job `%s` %s", clean(j.Job), seconds(j.Median)))
	}
	if len(r.Flaky) > 0 {
		parts = append(parts, "flaky: "+strings.Join(r.Flaky, ", "))
	}
	if len(parts) == 0 {
		return head + "no pull request runs in the last 90 days."
	}
	return head + strings.Join(parts, "; ") + "."
}

// ciBuilder collects the per-repository numbers and the signals of BuildCI.
type ciBuilder struct {
	byRepo  map[string]*CIRepo
	names   []string
	signals []CISignal
}

func (b *ciBuilder) repo(name string) *CIRepo {
	if r, ok := b.byRepo[name]; ok {
		return r
	}
	b.byRepo[name] = &CIRepo{Repo: name}
	b.names = append(b.names, name)
	return b.byRepo[name]
}

func (b *ciBuilder) health() CIHealth {
	slices.Sort(b.names)
	h := CIHealth{}
	for _, n := range b.names {
		h.Repos = append(h.Repos, *b.byRepo[n])
	}
	// A repository the factory cannot read has no judgment: its stored rows are old.
	for _, sg := range b.signals {
		if b.byRepo[sg.Repo].Unknown == "" {
			h.Signals = append(h.Signals, sg)
		}
	}
	return h
}

func (b *ciBuilder) addSources(rows []bookdb.CISourcesRow) {
	for _, s := range rows {
		r := b.repo(s.Repo)
		// Numbers from before a failed read are stale: the repository shows as unknown.
		if !s.LastOkAt.Valid || s.LastError != "" {
			r.Unknown = short(s.LastError, 120)
		}
	}
}

func (b *ciBuilder) addCounts(rows []bookdb.CIRunCountsRow) {
	for _, c := range rows {
		b.repo(c.Repo).Runs = c.Runs
	}
}

// group collects values by key, keeping the order in which the keys first appear.
func group[K comparable, V any](keys []K, vals []V) (order []K, by map[K][]V) {
	by = map[K][]V{}
	for i, k := range keys {
		if _, ok := by[k]; !ok {
			order = append(order, k)
		}
		by[k] = append(by[k], vals[i])
	}
	return order, by
}

func (b *ciBuilder) addJobs(rows []bookdb.CIJobSamplesRow) {
	keys, vals := make([]seriesKey, len(rows)), make([]float64, len(rows))
	for i, s := range rows {
		keys[i], vals[i] = seriesKey{s.Repo, s.Workflow, s.Job, s.Kind}, s.Secs
	}
	order, by := group(keys, vals)
	for _, k := range order {
		xs := by[k]
		r := b.repo(k.repo)
		recent := median(xs[max(0, len(xs)-ciRecent):])
		if k.kind == "pr" && (r.Slowest == nil || recent > r.Slowest.Median) {
			r.Slowest = &CIJob{Workflow: k.workflow, Job: k.job, Median: recent}
		}
		if JudgeSlow(xs) == CISlow {
			b.signals = append(b.signals, CISignal{
				Key: signalKey(CISlow, k.repo, k.workflow, k.job, k.kind), Repo: k.repo, Workflow: k.workflow, Job: k.job, Kind: k.kind, State: CISlow,
				Recent: recent, Before: median(baseline(xs)),
			})
		}
	}
}

func (b *ciBuilder) addWaits(rows []bookdb.CIRunWaitsRow) {
	type key struct{ repo, workflow string }
	keys, vals := make([]key, len(rows)), make([]float64, len(rows))
	for i, w := range rows {
		keys[i], vals[i] = key{w.Repo, w.Workflow}, w.Wait
	}
	order, by := group(keys, vals)
	for _, k := range order {
		xs := by[k]
		recent := xs[max(0, len(xs)-ciRecent):]
		w := &CIWait{Workflow: k.workflow, State: waitState(xs), Median: median(recent), P90: p90(recent)}
		if len(xs) >= ciRecent+ciBaseline {
			w.Before = median(baseline(xs))
		}
		if r := b.repo(k.repo); r.Wait == nil || w.Median > r.Wait.Median {
			r.Wait = w
		}
		if w.State == CISlow || w.State == CIOverCeiling {
			b.signals = append(b.signals, CISignal{
				Key: signalKey(w.State, k.repo, k.workflow, "", "pr"), Repo: k.repo, Workflow: k.workflow, Kind: "pr", State: w.State,
				Recent: w.Median, Before: w.Before,
			})
		}
	}
}

// waitState judges a pull request wait series: the ceiling first, then a step against its own history.
func waitState(xs []float64) CIState {
	switch {
	case JudgeCeiling(xs) == CIOverCeiling:
		return CIOverCeiling
	case JudgeSlow(xs) == CISlow:
		return CISlow
	case len(xs) < ciMinSamples:
		return CILearning
	}
	return CIOK
}

func (b *ciBuilder) addFlaky(rows []bookdb.CIJobAttemptsRow) {
	type key struct{ repo, workflow, job string }
	type run struct {
		key key
		id  int64
	}
	runKeys, conclusions := make([]run, len(rows)), make([]string, len(rows))
	for i, a := range rows {
		runKeys[i], conclusions[i] = run{key{a.Repo, a.Workflow, a.Job}, a.RunID}, a.Conclusion
	}
	order, by := group(runKeys, conclusions)
	jobRuns := map[key][][]string{}
	var jobs []key
	for _, r := range order {
		if _, ok := jobRuns[r.key]; !ok {
			jobs = append(jobs, r.key)
		}
		jobRuns[r.key] = append(jobRuns[r.key], by[r])
	}
	for _, k := range jobs {
		n := FlakyRuns(jobRuns[k])
		if JudgeFlaky(jobRuns[k]) != CIFlaky {
			continue
		}
		r := b.repo(k.repo)
		r.Flaky = append(r.Flaky, clean(k.workflow)+" / "+clean(k.job))
		b.signals = append(b.signals, CISignal{
			Key: signalKey(CIFlaky, k.repo, k.workflow, k.job, ""), Repo: k.repo, Workflow: k.workflow, Job: k.job, State: CIFlaky, Flaky: n,
		})
	}
}
