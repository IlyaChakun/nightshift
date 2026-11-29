package doors

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Regression (live round 2026-11-29): a task added through the MCP door on a chat app tenant
// sent its cards to channel "inbox", which the chat app rejects with channel_not_found.
func TestIdeaThreadUsesTheTenantsChannel(t *testing.T) {
	t.Parallel()
	chatTenant := func(channels map[string]string, owner string) config.Tenant {
		tn := config.Tenant{Name: "example-solo", Chat: config.Adapter{Adapter: "chat-app", Channels: channels}}
		tn.People.Owner.Chat = owner
		return tn
	}
	for _, tc := range []struct {
		name   string
		tenant config.Tenant
		want   string
	}{
		{"planning channel", chatTenant(map[string]string{"planning": "C1", "deployments": "C2"}, "U1"), "C1/"},
		{"owner chat without planning", chatTenant(map[string]string{"support": "C3"}, "U1"), "U1/"},
	} {
		got, err := IdeaThread(tc.tenant)
		if err != nil || got != tc.want {
			t.Errorf("%s: %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
	if _, err := IdeaThread(chatTenant(nil, "")); !errors.Is(err, ErrDoor) {
		t.Errorf("a chat tenant with nowhere to post: %v", err)
	}
	in := config.Tenant{Name: "example-solo", Chat: config.Adapter{Adapter: "inbox"}}
	a, _ := IdeaThread(in)
	b, _ := IdeaThread(in)
	if !strings.HasPrefix(a, chatapi.InboxChannel+"/") || len(a) <= len(chatapi.InboxChannel)+1 || a == b {
		t.Errorf("inbox threads must be new and distinct: %q %q", a, b)
	}
}

type postChat struct {
	ref  chatapi.MessageRef
	err  error
	sent []chatapi.Card
}

func (p *postChat) Post(_ context.Context, c chatapi.Card) (chatapi.MessageRef, error) {
	p.sent = append(p.sent, c)
	return p.ref, p.err
}

func (p *postChat) Events(context.Context) (<-chan chatapi.ChatEvent, error) {
	return nil, errors.New("not streamed")
}

type threadStore struct {
	got []bookdb.AdoptTaskThreadParams
	err error
}

func (s *threadStore) AdoptTaskThread(_ context.Context, arg bookdb.AdoptTaskThreadParams) (int64, error) {
	s.got = append(s.got, arg)
	return 1, s.err
}

func TestAdoptThreadsRecordsTheFirstCardsThread(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	chat := &postChat{ref: chatapi.MessageRef{Channel: "C1", ID: "1700000000.000100"}}
	store := &threadStore{}
	c := AdoptThreads(chat, store, nil)

	first := chatapi.Card{Tenant: "example-solo", TaskID: "7", Thread: chatapi.MessageRef{Channel: "planning"}}
	if _, err := c.Post(ctx, first); err != nil {
		t.Fatal(err)
	}
	if len(store.got) != 1 {
		t.Fatalf("adopted %d times, want 1", len(store.got))
	}
	g := store.got[0]
	if g.ThreadRef.String != "C1/1700000000.000100" || g.Pending.String != "planning/" || g.ID != 7 || g.Tenant != "example-solo" {
		t.Errorf("adopt params: %+v", g)
	}

	// A card in a thread, and a message of no task such as the digest, adopt nothing.
	_, _ = c.Post(ctx, chatapi.Card{Tenant: "example-solo", TaskID: "7", Thread: chatapi.MessageRef{Channel: "C1", ID: "1700000000.000100"}})
	_, _ = c.Post(ctx, chatapi.Card{Tenant: "example-solo", Thread: chatapi.MessageRef{Channel: "U1"}})
	if len(store.got) != 1 {
		t.Errorf("adopted %d times, want 1", len(store.got))
	}

	// A failed post adopts nothing and keeps its error, so the outbox retries it.
	chat.err = errors.New("slackapp: post: ratelimited")
	if _, err := c.Post(ctx, first); err == nil || len(store.got) != 1 {
		t.Errorf("failed post: %v, adopted %d", err, len(store.got))
	}

	// A failed adoption does not fail the post, or the outbox would post the card again.
	chat.err, store.err = nil, errors.New("book down")
	if _, err := c.Post(ctx, first); err != nil {
		t.Errorf("a failed adoption failed the post: %v", err)
	}
}
