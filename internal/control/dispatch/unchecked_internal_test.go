package dispatch

import (
	"testing"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

func TestCodeUncheckedReadsEveryRound(t *testing.T) {
	t.Parallel()
	run := func(flags ...string) []string {
		out := append([]string{"worker.turn.started", "worker.turn.finished"}, flags...)
		return append(out, "worker.check.started", "worker.check.finished")
	}
	cases := []struct {
		name  string
		kinds []string
		want  bool
	}{
		{"no check", nil, false},
		{"checked", run(), false},
		{"nothing ran", run("worker.check.nothing_to_run"), true},
		{"a stack without tools", run("worker.check.stack_absent", "worker.check.stack_unchecked"), true},
		{"only an absent stack", run("worker.check.stack_absent"), false},
		{"an earlier round's gap: a later round with other files does not lift it", append(run("worker.check.stack_unchecked"), run()...), true},
		{"a later round's gap", append(run(), run("worker.check.stack_unchecked")...), true},
		{"a check still running", append(run(), "worker.turn.started", "worker.turn.finished", "worker.check.nothing_to_run", "worker.check.started"), true},
	}
	for _, c := range cases {
		var events []bookdb.BookEvent
		for _, k := range c.kinds {
			events = append(events, bookdb.BookEvent{Kind: k})
		}
		if got := codeUnchecked(events); got != c.want {
			t.Errorf("%s: %t, want %t", c.name, got, c.want)
		}
	}
}
