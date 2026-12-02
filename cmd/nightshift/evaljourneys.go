package main

import (
	"context"
	"fmt"
	"io"
	"os/signal"
	"syscall"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/observability/journey"
	"github.com/ilyachakun/nightshift/internal/testing/journeyrun"
)

const journeysUsage = `usage: nightshift eval journeys --tenant <sandbox> --tag <run> [--timeout 45m] [--poll 20s]`

// evalJourneys is `nightshift eval journeys`: typical tasks end to end on a live instance with
// real models, each judged by the journey checks (docs/plan/journeys/README.md). It runs in the
// nightshift service of the development stack; deploy/upgrade.sh calls it before a stable
// upgrade. Exit 1 on any finding.
func evalJourneys(args []string, stdout, stderr io.Writer) int {
	f := newDoorFlags("eval journeys", stderr)
	tag := f.fs.String("tag", "", "names the tasks of this run: the short commit under test and the run time, so a rerun asks for a new change")
	timeout := f.fs.Duration("timeout", 45*time.Minute, "per journey, from the idea to a resting state")
	poll := f.fs.Duration("poll", 20*time.Second, "how often the run reads the book")
	if err := f.fs.Parse(args); err != nil {
		return exitUsage
	}
	if *tag == "" || *f.tenant == "" || *timeout <= 0 || *poll <= 0 {
		_, _ = fmt.Fprintln(stderr, journeysUsage)
		return exitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	var results []journeyrun.Result
	err := withDoors(ctx, f, func(ctx context.Context, d *doors.Doors, t config.Tenant) error {
		r := &journeyrun.Runner{
			Door: d, Book: journeyrun.Store{Q: bookdb.New(d.Pool)}, Tenant: t,
			Limits: journey.DefaultLimits(), Timeout: *timeout, Poll: *poll,
			Now: time.Now, Sleep: sleepCtx, Log: stdout,
		}
		var err error
		results, err = r.Run(ctx, *tag, journeyrun.Journeys())
		return err
	})
	failed := printJourneys(stdout, results)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "nightshift eval journeys: %v\n", err)
		return exitFailure
	}
	if failed {
		return exitFailure
	}
	return exitOK
}

// printJourneys writes one line per journey and one per finding; it says whether any failed.
func printJourneys(w io.Writer, results []journeyrun.Result) bool {
	failed := false
	for _, r := range results {
		verdict := "ok"
		if len(r.Findings) > 0 {
			verdict, failed = "FAILED", true
		}
		_, _ = fmt.Fprintf(w, "journey %s: task #%d in %s: %s\n", r.Journey, r.Task, r.State, verdict)
		for _, f := range r.Findings {
			_, _ = fmt.Fprintf(w, "  %s\n", f)
		}
	}
	return failed
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
