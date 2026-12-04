package dispatch

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/deploy"
)

// The note after a promotion says what happened: rolled back, still on the failed revision, or
// nothing deployed (review of #641: every failure read as "rolled back").
func TestPromotedTextNamesWhatHappened(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		res  deploy.PromoteResult
		want string
	}{
		{deploy.PromoteResult{Failed: "pilot", Outcome: deploy.RolledBack, Detail: "500"}, "failed and was rolled back"},
		{deploy.PromoteResult{Failed: "pilot", Outcome: deploy.RollbackImpossible, Detail: "500"}, "runs the failed one"},
		{deploy.PromoteResult{Failed: "pilot", Detail: "no target"}, "Nothing was deployed to pilot"},
		{deploy.PromoteResult{Released: []string{"pilot", "edge"}}, "live and smoke passed on pilot, edge"},
	} {
		if got := promotedText("pilot", c.res, false); !strings.Contains(got, c.want) {
			t.Errorf("promotedText(%+v) = %q, want %q in it", c.res, got, c.want)
		}
	}
}
