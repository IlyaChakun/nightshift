package summary

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// IdlePR is how long an open pull request may go without an update before the digest lists it.
const IdlePR = 24 * time.Hour

// holdLabels mark a pull request a person keeps for now: the digest does not list it as idle
// and no health task touches it.
var holdLabels = []string{"on-hold", "parked"}

// OnHold says whether the pull request carries one of the hold labels (on-hold, parked).
func (p PRActivity) OnHold() bool {
	for _, l := range p.Labels {
		for _, hold := range holdLabels {
			if strings.EqualFold(l, hold) {
				return true
			}
		}
	}
	return false
}

// listedAlerts is how many alerts the digest names one by one; the rest are counted.
const listedAlerts = 5

// Health is what the morning digest says about the repositories themselves: open alerts, idle
// pull requests and a red default branch. A part that could not be read is an error, never an
// empty list, so "unknown" does not read as "fine".
type Health struct {
	Alerts     []Alert
	AlertsErr  error
	Idle       []PRActivity
	Held       int // idle pull requests left out because they are on hold
	PRsErr     error
	MainFailed []string
	MainErr    error
	Now        time.Time
}

// BuildHealth reads the three signals for each repository (owner/name). Without a source the
// digest has no health part.
func BuildHealth(ctx context.Context, src RepoHealth, repos []string, now time.Time) *Health {
	if src == nil {
		return nil
	}
	h := &Health{Now: now}
	for _, r := range repos {
		a, err := src.OpenAlerts(ctx, r)
		h.AlertsErr = errors.Join(h.AlertsErr, wrap(r, err))
		for i := range a {
			a[i].Repo = r
		}
		h.Alerts = append(h.Alerts, a...)
		prs, err := src.OpenPullRequests(ctx, r)
		h.PRsErr = errors.Join(h.PRsErr, wrap(r, err))
		for _, p := range prs {
			p.Repo = r
			switch {
			case now.Sub(p.Updated) < IdlePR:
			case p.OnHold():
				h.Held++
			default:
				h.Idle = append(h.Idle, p)
			}
		}
		f, err := src.DefaultBranchFailures(ctx, r)
		h.MainErr = errors.Join(h.MainErr, wrap(r, err))
		for _, name := range f {
			h.MainFailed = append(h.MainFailed, r+": "+name)
		}
	}
	return h
}

func wrap(repo string, err error) error {
	if err == nil {
		return nil
	}
	return repoError{repo: repo, err: err}
}

// repoError is a health signal one repository could not give.
type repoError struct {
	repo string
	err  error
}

func (e repoError) Error() string { return e.repo + ": " + e.err.Error() }
func (e repoError) Unwrap() error { return e.err }

// maxReason bounds a reason that has no plain form, so a raw answer cannot fill the digest.
const maxReason = 120

// plainReason is a health error as one plain line per repository for the owner: the source's own
// short reason when it has one (a `Reason() string` method, such as no access), else the first
// line of the error, cut to maxReason.
func plainReason(err error) string {
	var parts []string
	var walk func(error)
	walk = func(e error) {
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			for _, x := range j.Unwrap() {
				walk(x)
			}
			return
		}
		prefix := ""
		if r, ok := errors.AsType[repoError](e); ok {
			prefix, e = r.repo+": ", r.err
		}
		var plain interface{ Reason() string }
		if errors.As(e, &plain) {
			parts = append(parts, prefix+plain.Reason())
			return
		}
		line, _, _ := strings.Cut(e.Error(), "\n")
		if r := []rune(line); len(r) > maxReason {
			line = string(r[:maxReason]) + "..."
		}
		parts = append(parts, prefix+line)
	}
	walk(err)
	return strings.Join(parts, "; ")
}

// block renders the health part for the digest; empty without a source.
func (h *Health) block() string {
	if h == nil {
		return ""
	}
	return h.Format()
}

// Format renders the health part: one line per signal, worst first.
func (h *Health) Format() string {
	var b strings.Builder
	b.WriteString("*Factory health*\n")
	switch {
	case h.MainErr != nil:
		fmt.Fprintf(&b, "• main: unknown (%s)\n", plainReason(h.MainErr))
	case len(h.MainFailed) > 0:
		fmt.Fprintf(&b, "• main is RED: %s\n", strings.Join(h.MainFailed, ", "))
	default:
		b.WriteString("• main: green\n")
	}
	h.formatAlerts(&b)
	switch {
	case h.PRsErr != nil:
		fmt.Fprintf(&b, "• open pull requests: unknown (%s)\n", plainReason(h.PRsErr))
	case len(h.Idle) == 0:
		fmt.Fprintf(&b, "• pull requests: none idle for 24 hours%s\n", h.held())
	default:
		fmt.Fprintf(&b, "• %d pull request(s) idle for 24 hours or more%s:\n", len(h.Idle), h.held())
		for _, p := range h.Idle[:min(len(h.Idle), listedAlerts)] {
			draft := ""
			if p.Draft {
				draft = " (draft)"
			}
			fmt.Fprintf(&b, "   #%d %s%s, idle %s\n", p.Number, p.Title, draft, duration(h.Now.Sub(p.Updated)))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func (h *Health) formatAlerts(b *strings.Builder) {
	if h.AlertsErr != nil {
		fmt.Fprintf(b, "• code-scanning alerts: unknown (%s)\n", plainReason(h.AlertsErr))
		return
	}
	if len(h.Alerts) == 0 {
		b.WriteString("• code-scanning alerts: none open\n")
		return
	}
	alerts := slices.Clone(h.Alerts)
	rank := map[string]int{"critical": 0, "high": 1, "error": 1, "medium": 2, "warning": 2}
	slices.SortStableFunc(alerts, func(x, y Alert) int {
		rx, ry := rank[x.Severity], rank[y.Severity]
		if rx == 0 && x.Severity != "critical" {
			rx = 3
		}
		if ry == 0 && y.Severity != "critical" {
			ry = 3
		}
		if rx != ry {
			return rx - ry
		}
		return x.Created.Compare(y.Created) // oldest first
	})
	fmt.Fprintf(b, "• %d code-scanning alert(s) open, oldest %s:\n", len(alerts), duration(h.Now.Sub(slices.MinFunc(alerts, func(x, y Alert) int { return x.Created.Compare(y.Created) }).Created)))
	for _, a := range alerts[:min(len(alerts), listedAlerts)] {
		fmt.Fprintf(b, "   #%d %s %s in %s, open %s\n", a.Number, a.Severity, a.Rule, a.Path, duration(h.Now.Sub(a.Created)))
	}
	if len(alerts) > listedAlerts {
		fmt.Fprintf(b, "   and %d more\n", len(alerts)-listedAlerts)
	}
}

// held names the idle pull requests left out as on hold, so the count does not read as missing.
func (h *Health) held() string {
	if h.Held == 0 {
		return ""
	}
	return fmt.Sprintf(" (%d on hold not listed)", h.Held)
}
