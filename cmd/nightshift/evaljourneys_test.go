package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/observability/journey"
	"github.com/ilyachakun/nightshift/internal/testing/journeyrun"
)

func TestEvalJourneysNeedsATenantAndATag(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"--tenant", "example-solo"}, {"--tag", "abc1234"}, {"--tenant", "example-solo", "--tag", "abc1234", "--timeout", "0s"}} {
		var out, errb bytes.Buffer
		if code := run(append([]string{"eval", "journeys"}, args...), &out, &errb); code != exitUsage || !strings.Contains(errb.String(), "eval journeys") {
			t.Errorf("%v: exit %d, %q", args, code, errb.String())
		}
	}
}

func TestPrintJourneysFailsOnAnyFinding(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	failed := printJourneys(&b, []journeyrun.Result{
		{Journey: "large-doc", Task: 4, State: "released"},
		{Journey: "spec-edit", Task: 5, State: "building", Findings: []journey.Finding{{Rule: journey.RuleStalled, Detail: "in building"}}},
	})
	want := "journey large-doc: task #4 in released: ok\njourney spec-edit: task #5 in building: FAILED\n  stalled: in building\n"
	if !failed || b.String() != want {
		t.Fatalf("failed %v, output:\n%s", failed, b.String())
	}
}
