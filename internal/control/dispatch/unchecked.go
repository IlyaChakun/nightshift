package dispatch

import (
	"slices"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// eventReviewUnchecked records that a change was held for a person because no check looked at its code.
const eventReviewUnchecked = "review.unchecked"

// The runner's events that say the latest patch was not compiled or linted: no verify command
// and no stack tool ran, or a stack's code is in the checkout and the worker had none of its tools.
var uncheckedKinds = []string{"worker.check.nothing_to_run", "worker.check.stack_unchecked"}

// codeUnchecked reports whether any check of the task said that nothing checked its code. It
// stays true for the task's later rounds: a round's patch holds only that round's changes, so a
// later round that touches other files must not lift the hold on code no tool compiled.
//
// Regression (a tenant's layout, 2026-12-02): the stacks were in api/ and web/, no stack tool
// ran, the project's verify built only docs, and a pull request that did not compile was merged
// without a person.
func codeUnchecked(events []bookdb.BookEvent) bool {
	return slices.ContainsFunc(events, func(e bookdb.BookEvent) bool { return slices.Contains(uncheckedKinds, e.Kind) })
}
