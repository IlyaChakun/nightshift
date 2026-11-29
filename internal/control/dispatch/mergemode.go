package dispatch

import (
	"encoding/json"
	"slices"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Merge modes of a spec: who merges the task's pull request (owner, 2026-11-29).
const (
	mergeByOwner   = "owner"
	mergeByFactory = "factory"
)

// eventMergeChosen carries the parent spec's merge choice to each task the spec made, since only
// the parent holds the spec.
const eventMergeChosen = "merge.chosen"

// ownerMerges says whether the owner's latest merge choice for the task is "owner". It reads the
// newest spec (or the copy on a task the spec made) that states a choice, so a later spec that
// leaves `merge` out keeps the earlier choice. It only makes review stricter: a held change waits
// for a person's Approve whatever the tenant's review mode, and the SLA never approves it;
// "factory" or no choice leaves the tenant's policy as it is.
func ownerMerges(events []bookdb.BookEvent) bool {
	for _, e := range slices.Backward(events) {
		if e.Kind != eventLeadSpec && e.Kind != eventMergeChosen {
			continue
		}
		var s struct {
			Merge string `json:"merge"`
		}
		if json.Unmarshal(e.Payload, &s) != nil || s.Merge == "" {
			continue
		}
		return s.Merge == mergeByOwner
	}
	return false
}
