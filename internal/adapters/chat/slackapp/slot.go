package slackapp

import (
	"context"
	"fmt"
	"sync"

	"github.com/slack-go/slack"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
)

// maxSlots bounds the status messages kept for editing; the oldest is dropped first, and its task
// then gets a new status message.
const maxSlots = 500

// slotMsg is the message a slot shows and the card version it shows.
type slotMsg struct {
	channel, ts string
	version     int
}

// slots keeps the message of each slot in memory: after a restart a slot starts a new message.
type slots struct {
	mu    sync.Mutex
	byKey map[string]slotMsg
	order []string
}

func (s *slots) get(key string) (slotMsg, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.byKey[key]
	return m, ok
}

func (s *slots) put(key string, m slotMsg) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byKey == nil {
		s.byKey = map[string]slotMsg{}
	}
	if _, seen := s.byKey[key]; !seen {
		s.order = append(s.order, key)
	}
	s.byKey[key] = m
	for len(s.order) > maxSlots {
		delete(s.byKey, s.order[0])
		s.order = s.order[1:]
	}
}

// postSlot edits the slot's message when there is one, and posts a new one otherwise. A card older
// than the one shown is dropped: deliveries may arrive out of order.
func (a *Adapter) postSlot(ctx context.Context, c chatapi.Card, opts []slack.MsgOption) (chatapi.MessageRef, error) {
	thread := chatapi.MessageRef{Channel: c.Thread.Channel, ID: c.Thread.ID}
	if m, ok := a.slots.get(c.Slot); ok {
		if c.Version < m.version {
			return thread, nil
		}
		if _, _, _, err := a.api.UpdateMessageContext(ctx, m.channel, m.ts, opts...); err == nil {
			a.slots.put(c.Slot, slotMsg{channel: m.channel, ts: m.ts, version: c.Version})
			return thread, nil
		}
		// The message is gone or cannot be edited: post a new one below.
	}
	if c.Thread.ID != "" {
		opts = append(opts, slack.MsgOptionTS(c.Thread.ID))
	}
	channel, ts, err := a.api.PostMessageContext(ctx, c.Thread.Channel, opts...)
	if err != nil {
		return chatapi.MessageRef{}, fmt.Errorf("slackapp: post: %w", err)
	}
	a.slots.put(c.Slot, slotMsg{channel: channel, ts: ts, version: c.Version})
	if thread.ID == "" {
		thread = chatapi.MessageRef{Channel: channel, ID: ts}
	}
	return thread, nil
}
