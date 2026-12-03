package readapi

import "testing"

func TestWhoNamesWorkerEventsAfterTheirRole(t *testing.T) {
	for actor, want := range map[string]string{
		"worker:builder": "builder", "worker:lead": "lead", "worker:verifier": "verifier",
		"worker:other": "worker", "system": "system", "conductor": "conductor",
		"host:alice": "owner", "door:abc": "owner", "U0PERSON1": "owner", "": "owner",
	} {
		if got := who(actor); got != want {
			t.Errorf("who(%q) = %q, want %q", actor, got, want)
		}
	}
}
