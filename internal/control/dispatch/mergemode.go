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

// ownerMerges says whether the task's last spec asks the owner to merge. It only makes review
// stricter: a held change waits for the owner's Approve whatever the tenant's review mode, and
// the SLA never approves it; "factory" or no choice leaves the tenant's policy as it is.
func ownerMerges(events []bookdb.BookEvent) bool {
	for _, e := range slices.Backward(events) {
		if e.Kind != eventLeadSpec {
			continue
		}
		var s struct {
			Merge string `json:"merge"`
		}
		return json.Unmarshal(e.Payload, &s) == nil && s.Merge == mergeByOwner
	}
	return false
}
