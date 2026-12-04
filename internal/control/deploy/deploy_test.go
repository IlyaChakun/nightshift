package deploy_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/adapters/deploy/fake"
	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

// memJournal is the journal in memory; a new Runner over the same memJournal stands for a restart.
type memJournal map[string]*deploy.Step

func (m memJournal) Start(_ context.Context, _ string, taskID int64, env, step string) (deploy.Step, error) {
	k := key(taskID, env, step)
	if s, ok := m[k]; ok {
		return *s, nil
	}
	m[k] = &deploy.Step{Name: step, Env: env}
	return *m[k], nil
}

func (m memJournal) Finish(_ context.Context, taskID int64, s deploy.Step) error {
	s.Done = true
	m[key(taskID, s.Env, s.Name)] = &s
	return nil
}

func (m memJournal) ClearPreview(_ context.Context, taskID int64) error {
	delete(m, key(taskID, "", deploy.StepUp))
	delete(m, key(taskID, "", deploy.StepSmoke))
	return nil
}

func (m memJournal) Reset(_ context.Context, taskID int64, env, step string) error {
	delete(m, key(taskID, env, step))
	return nil
}

// Record keeps a deployment as a step named by its outcome, once per environment, task and revision.
func (m memJournal) Record(_ context.Context, d deploy.Deployment) error {
	k := "deployment/" + d.Env + "/" + strconv.FormatInt(d.TaskID, 10) + "/" + string(d.Revision)
	if _, ok := m[k]; !ok {
		m[k] = &deploy.Step{Name: string(d.Outcome), Env: d.Env, Revision: d.Revision, Previous: d.Previous, Detail: d.Decision}
		m["last/"+d.Env] = &deploy.Step{Name: string(d.Outcome), Revision: d.Revision, Detail: strconv.FormatInt(d.TaskID, 10)}
	}
	return nil
}

func (m memJournal) Last(_ context.Context, tenant, env string) (deploy.Deployment, error) {
	if s, ok := m["last/"+env]; ok {
		id, _ := strconv.ParseInt(s.Detail, 10, 64)
		return deploy.Deployment{Tenant: tenant, Env: env, TaskID: id, Revision: s.Revision, Outcome: deploy.ReleaseOutcome(s.Name)}, nil
	}
	return deploy.Deployment{}, deploy.ErrNoDeployment
}

// deployments lists the recorded deployments as env:revision:outcome:previous, sorted.
func (m memJournal) deployments() []string {
	var out []string
	for k, s := range m {
		if strings.HasPrefix(k, "deployment/") {
			out = append(out, s.Env+":"+string(s.Revision)+":"+s.Name+":"+string(s.Previous))
		}
	}
	slices.Sort(out)
	return out
}

func key(id int64, env, step string) string {
	return strconv.FormatInt(id, 10) + "/" + env + "/" + step
}

var ctx = context.Background()

func job() deploy.Job {
	return deploy.Job{Tenant: "example-solo", TaskID: 1, TaskKey: "t1", Rev: "aaa"}
}

func TestPreviewReadyAndTeardown(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	r := &deploy.Runner{Journal: j, Deployer: d}
	res, err := r.Preview(ctx, job())
	if err != nil || res.Outcome != deploy.PreviewReady || res.Endpoint.URL == "" {
		t.Fatalf("preview = %+v, %v", res, err)
	}
	if err := r.Teardown(ctx, job()); err != nil {
		t.Fatal(err)
	}
	if st, _ := d.Status(ctx, deployapi.EnvRef{Tenant: "example-solo", Task: "t1"}); st.State != deployapi.EnvAbsent {
		t.Errorf("after teardown: %+v", st)
	}
	if len(j) != 0 {
		t.Errorf("journal after teardown: %v", j)
	}
}

func TestPreviewWithAFailedSmokeIsTheCodesFault(t *testing.T) {
	t.Parallel()
	d := fake.New()
	d.SetSmoke(deployapi.EnvRef{Tenant: "example-solo", Task: "t1"}, deployapi.SmokeResult{Detail: "login page is blank"})
	res, err := (&deploy.Runner{Journal: memJournal{}, Deployer: d}).Preview(ctx, job())
	if err != nil || res.Outcome != deploy.PreviewBroken || res.Detail != "login page is blank" {
		t.Fatalf("preview = %+v, %v", res, err)
	}
}

func TestPreviewRefusedRecipeIsTheCodesFault(t *testing.T) {
	t.Parallel()
	d := fake.New()
	d.FailNext("up", fmt.Errorf("service db mounts the host: %w", deployapi.ErrRefused))
	res, err := (&deploy.Runner{Journal: memJournal{}, Deployer: d}).Preview(ctx, job())
	if err != nil || res.Outcome != deploy.PreviewBroken || !strings.Contains(res.Detail, "mounts the host") {
		t.Fatalf("preview = %+v, %v; want a broken preview with the reason", res, err)
	}
}

func TestPreviewPlatformErrorIsNotACodeFailure(t *testing.T) {
	t.Parallel()
	d := fake.New()
	boom := errors.New("engine down")
	d.FailNext("up", boom)
	res, err := (&deploy.Runner{Journal: memJournal{}, Deployer: d}).Preview(ctx, job())
	if !errors.Is(err, boom) || res.Outcome == deploy.PreviewBroken {
		t.Fatalf("preview = %+v, %v; want the platform error", res, err)
	}
}

func TestSmokeIsNotRepeatedAfterARestart(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	if _, err := (&deploy.Runner{Journal: j, Deployer: d}).Preview(ctx, job()); err != nil {
		t.Fatal(err)
	}
	if _, err := (&deploy.Runner{Journal: j, Deployer: d}).Preview(ctx, job()); err != nil {
		t.Fatal(err)
	}
	if n := count(d.Calls(), "smoke"); n != 1 {
		t.Errorf("smoke ran %d times, want once; calls %v", n, d.Calls())
	}
}

func TestReleaseSmokeFailureRollsBackOnItsOwn(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	r := &deploy.Runner{Journal: j, Deployer: d}
	if res, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1"}); err != nil || res.Outcome != deploy.Released {
		t.Fatalf("first release = %+v, %v", res, err)
	}
	d.SetSmoke(deployapi.EnvRef{}, deployapi.SmokeResult{Detail: "checkout returns 500"})
	res, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 2, Rev: "r2"})
	if err != nil || res.Outcome != deploy.RolledBack || res.Previous != "r1" || res.Detail != "checkout returns 500" {
		t.Fatalf("second release = %+v, %v", res, err)
	}
	if got := d.Production(); got != "r1" {
		t.Errorf("production = %q, want r1 after the rollback", got)
	}
}

// A revision whose containers never become healthy fails the release call itself. The answer is
// the same as for a failed smoke: roll back, and do not retry the release.
func TestReleaseThatNeverComesUpRollsBackOnItsOwn(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	r := &deploy.Runner{Journal: j, Deployer: d}
	if _, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1"}); err != nil {
		t.Fatal(err)
	}
	d.FailRollout()
	boom := errors.New("engine down")
	two := deploy.Job{Tenant: "example-solo", TaskID: 2, Rev: "r2"}
	d.FailNext("rollback", boom)
	if _, err := r.Release(ctx, two); !errors.Is(err, boom) {
		t.Fatalf("first attempt err = %v, want the rollback failure", err)
	}
	res, err := (&deploy.Runner{Journal: j, Deployer: d}).Release(ctx, two) // the restart
	if err != nil || res.Outcome != deploy.RolledBack || res.Previous != "r1" || res.Detail == "" {
		t.Fatalf("resumed release = %+v, %v", res, err)
	}
	if got := d.Production(); got != "r1" {
		t.Errorf("production = %q, want r1", got)
	}
	if n := count(d.Calls(), "release r2"); n != 1 || count(d.Calls(), "smoke") != 1 { // the one smoke is r1's
		t.Errorf("release r2 ran %d times, smoke %d times; calls %v", n, count(d.Calls(), "smoke"), d.Calls())
	}
}

func TestFirstReleaseThatNeverComesUpHasNothingToRollBackTo(t *testing.T) {
	t.Parallel()
	d := fake.New()
	d.FailRollout()
	res, err := (&deploy.Runner{Journal: memJournal{}, Deployer: d}).Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1"})
	if err != nil || res.Outcome != deploy.RollbackImpossible {
		t.Fatalf("release = %+v, %v", res, err)
	}
}

func TestFailedFirstReleaseHasNothingToRollBackTo(t *testing.T) {
	t.Parallel()
	d := fake.New()
	d.SetSmoke(deployapi.EnvRef{}, deployapi.SmokeResult{Detail: "down"})
	res, err := (&deploy.Runner{Journal: memJournal{}, Deployer: d}).Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1"})
	if err != nil || res.Outcome != deploy.RollbackImpossible {
		t.Fatalf("release = %+v, %v", res, err)
	}
	if slices.Contains(d.Calls(), "rollback") {
		t.Error("rollback was called without a previous revision")
	}
}

// A crash after the release but before the smoke, and one after a failed rollback, must neither
// repeat the release nor lose the previous revision.
func TestReleaseResumesFromTheJournal(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	if _, err := (&deploy.Runner{Journal: j, Deployer: d}).Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1"}); err != nil {
		t.Fatal(err)
	}
	d.SetSmoke(deployapi.EnvRef{}, deployapi.SmokeResult{Detail: "500"})
	boom := errors.New("engine down")
	two := deploy.Job{Tenant: "example-solo", TaskID: 2, Rev: "r2"}
	d.FailNext("rollback", boom)
	if _, err := (&deploy.Runner{Journal: j, Deployer: d}).Release(ctx, two); !errors.Is(err, boom) {
		t.Fatalf("first attempt err = %v, want the rollback failure", err)
	}
	res, err := (&deploy.Runner{Journal: j, Deployer: d}).Release(ctx, two) // the restart
	if err != nil || res.Outcome != deploy.RolledBack || res.Previous != "r1" {
		t.Fatalf("resumed release = %+v, %v", res, err)
	}
	if n := count(d.Calls(), "release r2"); n != 1 {
		t.Errorf("release r2 ran %d times, want once; calls %v", n, d.Calls())
	}
}

func TestAnAdapterWithoutSmokePasses(t *testing.T) {
	t.Parallel()
	res, err := (&deploy.Runner{Journal: memJournal{}, Deployer: noSmoke{fake.New()}}).Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1"})
	if err != nil || res.Outcome != deploy.Released {
		t.Fatalf("release = %+v, %v", res, err)
	}
}

type noSmoke struct{ *fake.Deployer }

func (noSmoke) Smoke(context.Context, deployapi.EnvRef) (deployapi.SmokeResult, error) {
	return deployapi.SmokeResult{}, deployapi.ErrUnsupported
}

func count(calls []string, c string) int {
	n := 0
	for _, x := range calls {
		if x == c {
			n++
		}
	}
	return n
}

// A task that came back after a rollback releases a new revision: the old answers must not be reused.
func TestANewRevisionOfTheSameTaskReleasesAgain(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	r := &deploy.Runner{Journal: j, Deployer: d}
	d.SetSmoke(deployapi.EnvRef{}, deployapi.SmokeResult{Detail: "500"})
	if _, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1"}); err != nil {
		t.Fatal(err)
	}
	d.SetSmoke(deployapi.EnvRef{}, deployapi.SmokeResult{OK: true})
	res, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r2"})
	if err != nil || res.Outcome != deploy.Released {
		t.Fatalf("release of the fixed revision = %+v, %v", res, err)
	}
	if got := d.Production(); got != "r2" {
		t.Errorf("production = %q, want r2", got)
	}
}

// E2b: a release names its environment; one task's steps on each environment are apart (review
// of #634: a second environment never reuses the first one's answer), a failed smoke rolls back
// that environment only, and each result is recorded once.
func TestReleaseGoesToItsEnvironment(t *testing.T) {
	t.Parallel()
	d, j := fake.New(), memJournal{}
	r := &deploy.Runner{Journal: j, Deployer: d}
	if res, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1", Env: "local"}); err != nil || res.Outcome != deploy.Released {
		t.Fatalf("release to local = %+v, %v", res, err)
	}
	// The same task goes on to pilot: its steps there are apart from the ones on local.
	if res, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1", Env: "pilot", Decision: "button:example-owner"}); err != nil || res.Outcome != deploy.Released {
		t.Fatalf("release to pilot = %+v, %v", res, err)
	}
	d.SetSmoke(deployapi.EnvRef{Env: "pilot"}, deployapi.SmokeResult{Detail: "pilot answers 500"})
	res, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 2, Rev: "r2", Env: "pilot"})
	if err != nil || res.Outcome != deploy.RolledBack || res.Previous != "r1" {
		t.Fatalf("release of r2 to pilot = %+v, %v; want rolled back to r1", res, err)
	}
	if local, pilot, single := d.Live("local"), d.Live("pilot"), d.Production(); local != "r1" || pilot != "r1" || single != "" {
		t.Errorf("live: local %q, pilot %q, single target %q; want r1, r1 and nothing", local, pilot, single)
	}
	// A repeat after a restart records nothing new.
	if _, err := r.Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 2, Rev: "r2", Env: "pilot"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"local:r1:released:", "pilot:r1:released:", "pilot:r2:rolled_back:r1"}
	if got := j.deployments(); !slices.Equal(got, want) {
		t.Errorf("deployments = %v, want %v", got, want)
	}
	if got := j["deployment/pilot/1/r1"].Detail; got != "button:example-owner" {
		t.Errorf("decision of the pilot release = %q, want the person's button", got)
	}
}

// Review of #637: a release to the single release target is recorded under the name that
// environment has in the tenant's stages, never under an empty name.
func TestTheSingleTargetIsRecordedByName(t *testing.T) {
	t.Parallel()
	j := memJournal{}
	if _, err := (&deploy.Runner{Journal: j, Deployer: fake.New()}).Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 1, Rev: "r1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&deploy.Runner{Journal: j, Deployer: fake.New()}).Release(ctx, deploy.Job{Tenant: "example-solo", TaskID: 2, Rev: "r2", Name: "local"}); err != nil {
		t.Fatal(err)
	}
	if got, want := j.deployments(), []string{"local:r2:released:", "release:r1:released:"}; !slices.Equal(got, want) {
		t.Errorf("deployments = %v, want %v", got, want)
	}
}
