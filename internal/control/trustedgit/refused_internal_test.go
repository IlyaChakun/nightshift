package trustedgit

import (
	"errors"
	"testing"
)

// Only git's word about the patch makes it unfit for a retry; a failed process may pass next
// time (review of the fix for a patch retried forever, 2026-11-29).
func TestRefusedTellsAPatchFromAFailedProcess(t *testing.T) {
	for msg, want := range map[string]bool{
		"gitops: git apply: exit status 128: error: corrupt patch at line 11":                              true,
		"gitops: git apply: exit status 1: error: patch failed: a.md:3\nerror: a.md: patch does not apply": true,
		"gitops: git apply: exit status 1: error: b.txt: already exists in index":                          true,
		"gitops: git apply: exit status 128: error: No valid patches in input":                             true,
		"gitops: git apply: signal: killed: ":                                                              false,
		"gitops: git apply: exit status 128: fatal: unable to write new index file":                        false,
	} {
		if got := refused(errors.New(msg)); got != want {
			t.Errorf("refused(%q) = %v, want %v", msg, got, want)
		}
	}
}
