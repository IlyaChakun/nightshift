package periodic_test

import (
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/control/periodic"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// Regression (onboarding of a new tenant, 2026-11-29): after onboarding nobody told the owner
// how to talk to the factory. A new tenant gets one welcome note, a working one none.
func TestWelcomeGoesOnceToANewTenantOnly(t *testing.T) {
	db := pgtest.Start(t)
	if err := outbox.Migrate(t.Context(), db.Owner); err != nil {
		t.Fatal(err)
	}
	pool := db.ServicePool(t)
	ctx := t.Context()
	chat := &recorder{}
	o := &outbox.Outbox{Pool: pool, Senders: map[string]outbox.Sender{"chat": chat}, Mask: mask.NewMasker()}
	fresh := morningTenant()
	fresh.Chat.Channels = map[string]string{"planning": "C_PLAN"}
	for range 2 { // a restart is a new Welcome: still one note
		w := &periodic.Welcome{Pool: pool, Outbox: o, CanMessageOwner: canDM}
		for range 2 {
			if err := w.Run(ctx, fresh); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := o.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if len(chat.sent) != 1 {
		t.Fatalf("sent %d welcome notes, want 1", len(chat.sent))
	}
	if p := string(chat.sent[0].Payload); !strings.Contains(p, "C_PLAN") || !strings.Contains(p, "Approve") || !strings.Contains(p, "/ns status") || !strings.Contains(p, `\u0026lt;fact\u0026gt;`) {
		t.Fatalf("payload: %s", p)
	}

	working := soloTenant()
	if _, err := doors.AddTask(ctx, pool, working, "example-owner/example-solo", "work", "owner", doors.Plan{}); err != nil {
		t.Fatal(err)
	}
	if err := (&periodic.Welcome{Pool: pool, Outbox: o, CanMessageOwner: canDM}).Run(ctx, working); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Flush(ctx); err != nil || len(chat.sent) != 1 {
		t.Fatalf("a tenant with tasks got a welcome: %d %v", len(chat.sent), err)
	}
}
