package periodic

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Welcome posts one short note on how to work with the factory into a new tenant's planning
// channel (or the owner's chat), the first time the service runs it and before it has any task.
// The outbox key is the tenant's name, so it goes out once, whatever the restarts.
type Welcome struct {
	Pool   *pgxpool.Pool
	Outbox *outbox.Outbox
	// CanMessageOwner says whether the tenant's chat adapter can post without a task.
	CanMessageOwner func(config.Tenant) bool

	mu   sync.Mutex
	done map[string]bool
}

// Run queues the note once per tenant, only while the tenant has no task.
func (w *Welcome) Run(ctx context.Context, t config.Tenant) error {
	w.mu.Lock()
	if w.done == nil {
		w.done = map[string]bool{}
	}
	seen := w.done[t.Name]
	w.done[t.Name] = true
	w.mu.Unlock()
	if seen || w.CanMessageOwner == nil || !w.CanMessageOwner(t) {
		return nil
	}
	channel := t.Chat.Channels["planning"]
	if channel == "" {
		channel = t.People.Owner.Chat
	}
	if channel == "" {
		return nil
	}
	tasks, err := bookdb.New(w.Pool).ListActiveTasks(ctx, bookdb.ListActiveTasksParams{Tenant: t.Name, States: flow.Names(flow.Every)})
	if err != nil {
		w.forget(t.Name)
		return fmt.Errorf("welcome: %w", err)
	}
	if len(tasks) > 0 {
		return nil // a tenant that already works needs no welcome
	}
	card, err := json.Marshal(chatapi.Card{
		Tenant: t.Name, Kind: chatapi.CardBlocker, Text: WelcomeText(t), Thread: chatapi.MessageRef{Channel: channel},
	})
	if err != nil {
		return fmt.Errorf("welcome: %w", err)
	}
	if err := w.Outbox.Enqueue(ctx, bookdb.New(w.Pool), t.Name, 0, outbox.ChatTarget, "welcome:"+t.Name, card); err != nil {
		w.forget(t.Name)
		return err
	}
	return nil
}

func (w *Welcome) forget(name string) {
	w.mu.Lock()
	delete(w.done, name)
	w.mu.Unlock()
}

// WelcomeText says, in plain words, where to write, what happens, which buttons decide and
// where results appear.
func WelcomeText(t config.Tenant) string {
	morning := orDefault(t.Schedule.MorningSummary, defaultMorning)
	// The text has no markup of its own: escape all of it, so <fact> shows as written.
	return chatapi.Escape(fmt.Sprintf(`Nightshift is connected to %s.

How to work with it:
• Write what you want as a new message here: an idea, a bug, a change. One message is one task.
• Lead answers in the thread: it restates the task and asks what is unclear. Reply in that thread.
• Then Lead posts a spec with the buttons Approve, Edit and Reject. Nothing is built before Approve.
• Builder and Verifier do the work behind the factory's checks. The result is a pull request: it comes to you for review, as the review mode of this project says.
• Every morning at %s (%s) a digest lists what was merged and decided.
• Commands: /ns status (what is in work), /ns memory, /ns remember <fact>, /ns search <words>.`,
		t.Name, morning, orDefault(t.Schedule.Timezone, "UTC")))
}
