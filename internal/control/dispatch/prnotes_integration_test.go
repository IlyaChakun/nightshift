package dispatch_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	codefake "github.com/ilyachakun/nightshift/internal/adapters/github/fake"
	"github.com/ilyachakun/nightshift/internal/customization/config"
)

// threadRig is a rig whose task has a chat thread and an outbox.
func threadRig(t *testing.T, lang string) *rig {
	t.Helper()
	r := escalationRig(t, lang)
	r.task.ThreadRef = pgtype.Text{String: "C1/1.0", Valid: true}
	if _, err := r.c.Pool.Exec(t.Context(), `UPDATE book.tasks SET thread_ref = $2 WHERE id = $1`, r.task.ID, r.task.ThreadRef.String); err != nil {
		t.Fatal(err)
	}
	return r
}

// T4 (owner, 2026-11-29): a task was released without a word in its chat thread. The thread now
// gets the pull request link once the pull request is recorded and one done line before the task
// leaves merging, each once however often the conductor looks.
func TestTheTaskThreadHearsOfThePullRequestAndTheMerge(t *testing.T) {
	for lang, want := range map[string][2]string{
		"en": {"Builder opened pull request #1", "Done: pull request #1 is merged. CI passed on the merged head: test."},
		"ru": {"Builder открыл pull request #1", "Готово: pull request #1 смержен. CI прошёл на этом коммите: test."},
	} {
		t.Run(lang, func(t *testing.T) {
			r := threadRig(t, lang)
			r.withGate(config.Review{Mode: "all"}, "solo")
			r.toReady()
			opened := r.cardsKeyed("pr-opened:%")
			if len(opened) != 1 || !strings.Contains(opened[0].Text, want[0]) || opened[0].Thread.Channel != "C1" || opened[0].Thread.ID != "1.0" {
				t.Fatalf("pr-opened cards %+v, want one in the task thread", opened)
			}
			if n := len(r.cardsKeyed("merged:%")); n != 0 {
				t.Fatalf("%d done lines before the merge", n)
			}
			r.advance()
			r.advance()
			if pr, _ := r.twin.PR("example/app", 1); !pr.Merged {
				t.Fatalf("the pull request was not merged; task is %s", r.task.State)
			}
			merged := r.cardsKeyed("merged:%")
			if len(merged) != 1 || merged[0].Text != want[1] {
				t.Fatalf("done lines %+v, want one %q", merged, want[1])
			}
			if n := len(r.cardsKeyed("pr-opened:%")); n != 1 {
				t.Fatalf("%d pr-opened notes after the merge, want 1", n)
			}
		})
	}
}

// Review of #529: a team merge on the code host ended the task without the done line.
func TestATeamMergeTellsTheThreadToo(t *testing.T) {
	r := threadRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "team")
	r.toReview("feature.txt")
	r.advance()
	r.twin.AddReview("example/app", 1, codefake.Review{User: "lead", State: "approved", CommitSHA: r.task.HeadSha.String})
	r.advance()
	r.advance() // ready -> handed_off
	r.twin.Merge("example/app", 1)
	r.advance()
	if r.task.State != "merged_by_team" {
		t.Fatalf("after the team merged: %s", r.task.State)
	}
	if merged := r.cardsKeyed("merged:%"); len(merged) != 1 {
		t.Fatalf("done lines %+v, want one", merged)
	}
}

// J15 step 2: Builder's worker has no Docker, so its report says what it did not run; the done line
// names the checks that CI ran green on the head (sorted, at most six), and a skipped or
// not-green check is not credited.
func TestTheDoneLineCreditsTheChecksThatPassed(t *testing.T) {
	r := threadRig(t, "en")
	r.withGate(config.Review{Mode: "all"}, "solo")
	r.toReady()
	var checks []codefake.Check
	for _, name := range []string{"h", "g", "f", "e", "d", "c", "b", "a"} {
		checks = append(checks, codefake.Check{Name: name, Status: "completed", Conclusion: "success"})
	}
	checks = append(checks, codefake.Check{Name: "optional", Status: "completed", Conclusion: "skipped"})
	r.twin.SetChecks("example/app", r.task.HeadSha.String, checks...)
	r.advance()
	r.advance()
	merged := r.cardsKeyed("merged:%")
	want := "Done: pull request #1 is merged. CI passed on the merged head: a, b, c, d, e, f and 2 more."
	if len(merged) != 1 || merged[0].Text != want {
		t.Fatalf("done lines %+v, want one %q", merged, want)
	}
}
