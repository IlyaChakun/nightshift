package tracking

import "testing"

func TestPriorityNameRoundTrip(t *testing.T) {
	t.Parallel()
	for name, prio := range trackerPriorities {
		if got := priorityName(prio); got != name {
			t.Errorf("priorityName(%d) = %q, want %q", prio, got, name)
		}
	}
	if len(trackerPriorities) != 4 {
		t.Errorf("trackerPriorities has %d entries, want 4", len(trackerPriorities))
	}
}

func TestPriorityNameBetweenSteps(t *testing.T) {
	t.Parallel()
	tests := []struct {
		prio int32
		want string
	}{
		{100, "P0"},
		{10, "P0"},
		{9, "P1"},
		{7, "P1"},
		{5, "P1"},
		{4, "P2"},
		{3, "P2"},
		{0, "P2"},
		{-1, "P3"},
		{-5, "P3"},
		{-20, "P3"},
	}
	for _, tc := range tests {
		if got := priorityName(tc.prio); got != tc.want {
			t.Errorf("priorityName(%d) = %q, want %q", tc.prio, got, tc.want)
		}
	}
}
