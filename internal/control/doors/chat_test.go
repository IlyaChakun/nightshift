package doors

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/customization/config"
)

func TestRouteTenantFor(t *testing.T) {
	t.Parallel()
	a := config.Tenant{Name: "example-solo", Chat: config.Adapter{Channels: map[string]string{"planning": "C1"}}}
	b := config.Tenant{Name: "example-team", Chat: config.Adapter{Channels: map[string]string{"planning": "C2"}}}
	shared := Route{Tenants: []config.Tenant{a, b}}
	if got, ok := shared.TenantFor("C2"); !ok || got.Name != "example-team" {
		t.Errorf("C2 → %q, %v", got.Name, ok)
	}
	if _, ok := shared.TenantFor("C9"); ok {
		t.Error("an unknown channel on a shared adapter must not match")
	}
	if got, ok := (Route{Tenants: []config.Tenant{a}}).TenantFor("C9"); !ok || got.Name != "example-solo" {
		t.Errorf("single tenant → %q, %v", got.Name, ok)
	}
}

func TestReplyText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		ack  ack
		msg  string
		want string
	}{
		{"new, ru", ackCreated, "Тест 2: добавь в README раздел про запуск", "Принял, это задача #7. Lead подготовит спеку и пришлёт её сюда на согласование."},
		{"new, en", ackCreated, "Add CSV export", "Got it, this is task #7. Lead will draft a spec and post it here for your OK."},
		{"ru with english terms", ackCreated, "Сделай retry для webhook", "Принял, это задача #7. Lead подготовит спеку и пришлёт её сюда на согласование."},
		{"on a spec, en", ackOnSpec, "one more thing", "Saved on task #7. The spec waits for your decision: press Edit to send this to Lead for an answer or a new spec."},
		{"escalated, en", ackOnDecision, "try fewer columns", "Saved on task #7. The task waits for your decision on its card: Revisit sends this to Lead."},
		{"Lead not on it, ru", ackRecorded, "ещё футер", "Записал в задачу #7. Lead сейчас не работает над задачей, поэтому ответа здесь не будет."},
		{"empty defaults to en", ackRecorded, "", "Saved on task #7. Lead is not working on the task now, so this gets no answer here."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := replyText(tt.ack, 7, chatapi.IsRussian(tt.msg))
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if strings.Contains(got, tt.msg) && tt.msg != "" {
				t.Errorf("reply echoes the message: %q", got)
			}
		})
	}
}

// Regression (owner, 2026-11-29): while Lead talks about a task, an owner message gets only the 👀
// reaction, no text; a text comes only where a button is needed or nobody will answer.
func TestAckSaysWhoAnswers(t *testing.T) {
	t.Parallel()
	cases := []struct {
		state   flow.State
		created bool
		want    ack
	}{
		{flow.Idea, true, ackCreated},
		{flow.Idea, false, ackNone},
		{flow.Grilling, false, ackNone},
		{flow.DocChecks, false, ackNone},
		{flow.Spec, false, ackOnSpec},
		{flow.DesignReview, false, ackRecorded}, // Edit is refused there
		{flow.Escalated, false, ackOnDecision},
		{flow.Building, false, ackRecorded},
		{flow.Released, false, ackRecorded},
	}
	for _, c := range cases {
		if got := ackOf(c.state, c.created); got != c.want {
			t.Errorf("%s (created %t): ack %d, want %d", c.state, c.created, got, c.want)
		}
	}
}
