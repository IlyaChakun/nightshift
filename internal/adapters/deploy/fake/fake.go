// Package fake is the deploy twin for tests: it keeps environments in memory and follows the
// contract of deployapi.Deployer (idempotent operations, the previous revision on release,
// status after a restart) so conductor logic is tested without Docker, a server or a cluster.
// One twin stands for one tenant's stack: its environments are keyed by name, previews by EnvRef.
package fake

import (
	"context"
	"fmt"
	"sync"

	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

// Deployer implements deployapi.Deployer in memory.
type Deployer struct {
	mu       sync.Mutex
	envs     map[deployapi.EnvRef]deployapi.EnvStatus
	live     map[string]deployapi.Revision     // the live revision of each environment
	released map[releaseKey]deployapi.Released // replay of a repeated Release
	smoke    map[deployapi.EnvRef]deployapi.SmokeResult
	fail     map[string]error
	calls    []string
	bad      map[deployapi.Revision]bool // revisions whose rollout does not become healthy
	badNext  bool                        // the next new revision is one of them
}

var _ deployapi.Deployer = (*Deployer)(nil)

// New returns a twin with nothing running.
func New() *Deployer {
	return &Deployer{
		envs:     map[deployapi.EnvRef]deployapi.EnvStatus{},
		live:     map[string]deployapi.Revision{},
		released: map[releaseKey]deployapi.Released{},
		bad:      map[deployapi.Revision]bool{},
		smoke:    map[deployapi.EnvRef]deployapi.SmokeResult{},
		fail:     map[string]error{},
	}
}

// FailNext makes the next call of op ("up", "down", "release", "smoke", "rollback" or "status")
// return err once, as a real platform does when it is down.
func (d *Deployer) FailNext(op string, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fail[op] = err
}

// FailRollout makes the next new revision that is released start and stay unhealthy, as a
// revision whose healthcheck fails does on a real platform: Release returns ErrRolloutFailed
// with the previous revision (again on a repeat), and production stays on it until a rollback.
func (d *Deployer) FailRollout() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.badNext = true
}

// Bad makes rev a revision that starts and stays unhealthy each time it is released.
func (d *Deployer) Bad(rev deployapi.Revision) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.bad[rev] = true
}

// SetSmoke fixes the result Smoke returns for an environment; without it a healthy environment
// passes and any other fails.
func (d *Deployer) SetSmoke(e deployapi.EnvRef, r deployapi.SmokeResult) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.smoke[key(e)] = r
}

// SetState forces an environment into a state, for example "unhealthy" after a crash.
func (d *Deployer) SetState(e deployapi.EnvRef, s deployapi.EnvState) {
	d.mu.Lock()
	defer d.mu.Unlock()
	st := d.envs[key(e)]
	st.State = s
	d.envs[key(e)] = st
}

// Calls returns the operations seen so far, as "op" or "op rev".
func (d *Deployer) Calls() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.calls...)
}

// Production returns the revision that is live now in the single release target (the
// environment with no name), or "" before the first release.
func (d *Deployer) Production() deployapi.Revision { return d.Live("") }

// Live returns the revision that is live now in the named environment, or "" before its first
// release.
func (d *Deployer) Live(env string) deployapi.Revision {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.live[env]
}

type releaseKey struct {
	env string
	rev deployapi.Revision
}

// key maps every reference to an environment to one entry per environment name, whatever tenant
// it carries: the twin stands for one tenant's stack.
func key(e deployapi.EnvRef) deployapi.EnvRef {
	if e.Task == "" {
		return deployapi.EnvRef{Env: e.Env}
	}
	return e
}

// begin records a call and returns the injected failure for it, if any. Callers hold d.mu.
func (d *Deployer) begin(op string, rev deployapi.Revision) error {
	if rev != "" {
		d.calls = append(d.calls, op+" "+string(rev))
	} else {
		d.calls = append(d.calls, op)
	}
	if err := d.fail[op]; err != nil {
		delete(d.fail, op)
		return err
	}
	return nil
}

// Up starts the environment at rev. The same revision again is a no-op; another one replaces it.
func (d *Deployer) Up(_ context.Context, e deployapi.EnvRef, rev deployapi.Revision) (deployapi.Endpoint, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.begin("up", rev); err != nil {
		return deployapi.Endpoint{}, err
	}
	if e.Task == "" {
		return deployapi.Endpoint{}, fmt.Errorf("fake deploy: up of %q needs a task; production comes up by release", e.Tenant)
	}
	d.envs[key(e)] = deployapi.EnvStatus{State: deployapi.EnvHealthy, Revision: rev}
	return deployapi.Endpoint{URL: fmt.Sprintf("http://%s-%s.preview.invalid", e.Tenant, e.Task)}, nil
}

// Down removes a preview; an absent one is not an error.
func (d *Deployer) Down(_ context.Context, e deployapi.EnvRef) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.begin("down", ""); err != nil {
		return err
	}
	if e.Task == "" {
		return fmt.Errorf("fake deploy: down of %q: production changes by release or rollback: %w", e.Tenant, deployapi.ErrUnsupported)
	}
	delete(d.envs, key(e))
	delete(d.smoke, key(e))
	return nil
}

// Release makes rev live in e and reports the revision it replaced there. A repeated release of
// the same revision returns the first answer, so a retry after a restart cannot lose the way back.
func (d *Deployer) Release(_ context.Context, e deployapi.EnvRef, rev deployapi.Revision) (deployapi.Released, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.begin("release", rev); err != nil {
		return deployapi.Released{}, err
	}
	if e.Task != "" {
		return deployapi.Released{}, fmt.Errorf("fake deploy: a preview is not released: %w", deployapi.ErrUnsupported)
	}
	k := key(e)
	if r, ok := d.released[releaseKey{e.Env, rev}]; ok && d.live[e.Env] == rev {
		if d.bad[rev] {
			return r, fmt.Errorf("fake deploy: release %s: %w", rev, deployapi.ErrRolloutFailed)
		}
		return r, nil
	}
	r := deployapi.Released{Revision: rev, Previous: d.live[e.Env]}
	d.released[releaseKey{e.Env, rev}] = r
	d.live[e.Env] = rev
	if d.badNext {
		d.bad[rev], d.badNext = true, false
	}
	if d.bad[rev] {
		d.envs[k] = deployapi.EnvStatus{State: deployapi.EnvUnhealthy, Revision: rev, Previous: r.Previous}
		return r, fmt.Errorf("fake deploy: release %s: %w", rev, deployapi.ErrRolloutFailed)
	}
	d.envs[k] = deployapi.EnvStatus{State: deployapi.EnvHealthy, Revision: rev}
	return r, nil
}

// Smoke reports the configured result for e, or health by default.
func (d *Deployer) Smoke(_ context.Context, e deployapi.EnvRef) (deployapi.SmokeResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.begin("smoke", ""); err != nil {
		return deployapi.SmokeResult{}, err
	}
	if r, ok := d.smoke[key(e)]; ok {
		return r, nil
	}
	if st := d.envs[key(e)]; st.State != deployapi.EnvHealthy {
		return deployapi.SmokeResult{Detail: "environment is " + string(stateOrAbsent(st.State))}, nil
	}
	return deployapi.SmokeResult{OK: true}, nil
}

// Rollback makes to the live revision of e again.
func (d *Deployer) Rollback(_ context.Context, e deployapi.EnvRef, to deployapi.Revision) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.begin("rollback", to); err != nil {
		return err
	}
	if e.Task != "" {
		return fmt.Errorf("fake deploy: a preview is not rolled back: %w", deployapi.ErrUnsupported)
	}
	d.live[e.Env] = to
	d.envs[key(e)] = deployapi.EnvStatus{State: deployapi.EnvHealthy, Revision: to}
	return nil
}

// Status reports an environment; an EnvRef without a task is one of the tenant's environments.
func (d *Deployer) Status(_ context.Context, e deployapi.EnvRef) (deployapi.EnvStatus, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.begin("status", ""); err != nil {
		return deployapi.EnvStatus{}, err
	}
	st, ok := d.envs[key(e)]
	if !ok {
		return deployapi.EnvStatus{State: deployapi.EnvAbsent}, nil
	}
	return st, nil
}

func stateOrAbsent(s deployapi.EnvState) deployapi.EnvState {
	if s == "" {
		return deployapi.EnvAbsent
	}
	return s
}
