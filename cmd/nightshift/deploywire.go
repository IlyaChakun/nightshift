package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/ilyachakun/nightshift/internal/adapters/deploy/remote"
	"github.com/ilyachakun/nightshift/internal/control/deploy"
	"github.com/ilyachakun/nightshift/internal/control/dispatch"
	"github.com/ilyachakun/nightshift/internal/control/train"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/deployapi"
)

const kindComposeLocal = "compose-local"

// deployWire connects one tenant's conductor to the deployer service: previews at the gate and
// the release in the merge train. It reads the tenant's capabilities from the base branch on every
// use, so a change to project.yaml takes effect after it is merged, never before.
type deployWire struct {
	url, token string
	q          *bookdb.Queries
	c          *dispatch.Conductor
	tenant     config.Tenant
}

// specFor turns a project's capabilities into what the deployer needs for op ("preview" or
// "release"). It reports whether the capability can use the compose-local adapter.
func specFor(caps config.Capabilities, op, base string) (remote.Spec, bool) {
	capab := caps.Release
	if op == "preview" {
		capab = caps.Preview
	}
	if capab == nil || capab.Kind != kindComposeLocal {
		return remote.Spec{}, false
	}
	spec := remote.Spec{File: capab.File, Entry: capab.Entry, CPUs: capab.CPUs, Memory: capab.Memory, Base: base}
	if p := caps.Preview; p != nil && p.Kind == kindComposeLocal {
		// The release serves the same entry service, and its limits apply there too.
		spec.Entry, spec.CPUs, spec.Memory = p.Entry, p.CPUs, p.Memory
		if spec.File == "" {
			spec.File = p.File
		}
	}
	// A project's own smoke command is not sent: the deployer must not run project code while it
	// holds the engine. Health checks still gate the preview and the release.
	return spec, spec.File != ""
}

// project reads .nightshift/project.yaml of repo at the head of the base branch, from a fresh
// mirror: the merge commit may not be in it yet. ok is false when the file is absent.
func (w *deployWire) project(ctx context.Context, repo string) (doc, base string, ok bool, err error) {
	c := w.c
	base = c.BaseBranch
	if base == "" {
		base = "main"
	}
	mirror, err := c.RefreshMirror(ctx, repo)
	if err != nil {
		return "", "", false, err
	}
	// Show takes a commit, not a branch name.
	sha, err := c.Git.Rev(ctx, mirror, base)
	if err != nil {
		return "", "", false, fmt.Errorf("deploy: %w", err)
	}
	doc, ok, err = c.Git.Show(ctx, mirror, strings.TrimSpace(sha), ".nightshift/project.yaml")
	return doc, base, ok, err
}

// client is the deploy runner of repo on the deployer service with one recipe.
func (w *deployWire) client(repo string, spec remote.Spec) (*deploy.Runner, error) {
	if w.url == "" {
		return nil, errors.New("deploy: configured release requires a deployer URL")
	}
	cl := &remote.Client{URL: w.url, Token: w.token, Tenant: w.tenant.Name, Repo: repo, Spec: spec}
	return &deploy.Runner{Journal: deploy.BookJournal{Q: w.q}, Deployer: cl}, nil
}

// runner builds the preview steps of repo, or false when the tenant has none.
func (w *deployWire) runner(ctx context.Context, repo string) (*deploy.Runner, bool, error) {
	doc, base, ok, err := w.project(ctx, repo)
	if err != nil || !ok {
		return nil, false, err
	}
	caps, err := config.ParseCapabilities([]byte(doc))
	if errors.Is(err, config.ErrNoCapabilities) {
		w.log().WarnContext(ctx, "project.yaml has no capabilities block: previews and releases are off", "repo", repo)
		return nil, false, nil // a project without deploy targets: previews and releases are off, the task goes on
	}
	if err != nil {
		return nil, false, err
	}
	spec, ok := specFor(caps, "preview", base)
	if !ok {
		return nil, false, nil
	}
	run, err := w.client(repo, spec)
	return run, err == nil, err
}

// stages builds the way of a merged revision of repo along the tenant's environments (design
// section 17, "Environments and promotion"): one stage per environment, each with its own recipe
// on the deployer service, none when the project has no release target.
func (w *deployWire) stages(ctx context.Context, repo string) ([]deploy.Stage, error) {
	doc, base, ok, err := w.project(ctx, repo)
	if err != nil || !ok {
		return nil, err
	}
	caps, err := config.ParseCapabilities([]byte(doc))
	if errors.Is(err, config.ErrNoCapabilities) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	envs, err := config.Stages(w.tenant, []byte(doc))
	if err != nil {
		return nil, fmt.Errorf("deploy: %w", err)
	}
	out := make([]deploy.Stage, 0, len(envs))
	for i, e := range envs {
		st := deploy.Stage{Env: e.Name, Name: e.Name, Auto: e.Promote == config.PromoteAuto}
		if e.Legacy {
			st.Env = ""
		}
		if e.Target != nil && e.Target.Release != nil {
			c := caps
			c.Release = e.Target.Release
			spec, ok := specFor(c, "release", base)
			switch {
			case !ok && (i == 0 || e.Legacy):
				return nil, fmt.Errorf("deploy: environment %s: release %q needs a supported adapter and recipe", e.Name, e.Target.Release.Kind)
			case !ok:
				// A later environment the factory cannot deploy stops the way there; the ones before
				// still get the revision (review of #638).
				w.log().WarnContext(ctx, "environment has no supported deploy adapter: promotion stops before it", "environment", e.Name, "kind", e.Target.Release.Kind)
				out = append(out, st)
				continue
			}
			if st.Runner, err = w.client(repo, spec); err != nil {
				return nil, err
			}
		}
		out = append(out, st)
	}
	return out, nil
}

func (w *deployWire) log() *slog.Logger {
	if w.c.Log != nil {
		return w.c.Log
	}
	return slog.New(slog.DiscardHandler)
}

// install sets the hooks on the conductor and its train.
func (w *deployWire) install() {
	if w.url != "" {
		w.c.Deploys = func(ctx context.Context, _ config.Tenant, task bookdb.BookTask) (*deploy.Runner, bool, error) {
			return w.runner(ctx, task.Repo)
		}
	}
	w.c.Train.Releases = func(ctx context.Context, repo string) (bool, error) {
		st, err := w.stages(ctx, repo)
		return len(st) > 0 && st[0].Runner != nil && (st[0].Auto || st[0].Env == ""), err
	}
	w.c.Train.Release = func(ctx context.Context, job train.Job, mergeSHA string) (deploy.ReleaseResult, bool, error) {
		st, err := w.stages(ctx, job.PR.Repo)
		if err != nil {
			return deploy.ReleaseResult{}, false, err
		}
		res, err := deploy.Promote(ctx, deploy.Job{Tenant: job.Tenant, TaskID: job.TaskID, Rev: deployapi.Revision(mergeSHA)}, st)
		if err != nil {
			return deploy.ReleaseResult{}, false, err
		}
		if res.Waiting != "" || res.Failed != "" {
			// The card for a person (E3b) and the task with the log (E4) are later plan items.
			w.log().WarnContext(ctx, "promotion stopped", "tenant", job.Tenant, "task", job.TaskID, "revision", mergeSHA,
				"released", res.Released, "waiting", res.Waiting, "failed", res.Failed, "detail", res.Detail)
		}
		return res.First, res.Ran, nil
	}
}
