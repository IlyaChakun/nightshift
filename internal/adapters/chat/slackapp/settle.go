package slackapp

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/slack-go/slack"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
)

// maxClicks bounds the clicks kept for Settle; a card is settled seconds after its click.
const maxClicks = 200

// click is what Settle needs of a clicked card: its blocks, its fallback text, the pressed button
// and who pressed it. Slack sends them with the click, so Settle reads nothing back.
type click struct {
	blocks      []slack.Block
	text, label string
	user        string
}

// clickCache keeps the latest clicks by card message, oldest dropped first.
type clickCache struct {
	mu    sync.Mutex
	byMsg map[string]click
	order []string
}

func clickKey(channel, ts string) string { return channel + "/" + ts }

func (c *clickCache) remember(cb slack.InteractionCallback) {
	if len(cb.ActionCallback.BlockActions) == 0 || cb.Message.Timestamp == "" {
		return
	}
	act := cb.ActionCallback.BlockActions[0]
	label := act.ActionID
	if act.Text.Text != "" {
		label = act.Text.Text
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byMsg == nil {
		c.byMsg = map[string]click{}
	}
	key := clickKey(cb.Channel.ID, cb.Message.Timestamp)
	if _, seen := c.byMsg[key]; !seen {
		c.order = append(c.order, key)
	}
	c.byMsg[key] = click{blocks: cb.Message.Blocks.BlockSet, text: cb.Message.Text, label: label, user: cb.User.ID}
	for len(c.order) > maxClicks {
		delete(c.byMsg, c.order[0])
		c.order = c.order[1:]
	}
}

func (c *clickCache) take(channel, ts string) (click, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cl, ok := c.byMsg[clickKey(channel, ts)]
	return cl, ok
}

// errNoClick means the card's click is not known here, for example after a restart.
var errNoClick = errors.New("slackapp: the click on this card is not known")

// Settle rewrites a clicked card: the same text, no buttons, and one line with the choice and who
// made it, so the owner sees at once that the press was taken.
func (a *Adapter) Settle(ctx context.Context, s chatapi.Settle) error {
	cl, ok := a.clicks.take(s.Card.Channel, s.Card.ID)
	if !ok {
		return errNoClick
	}
	blocks := settled(cl, s.Note)
	if _, _, _, err := a.api.UpdateMessageContext(ctx, s.Card.Channel, s.Card.ID,
		slack.MsgOptionText(cl.text, false), slack.MsgOptionBlocks(blocks...)); err != nil {
		return fmt.Errorf("slackapp: settle: %w", err)
	}
	return nil
}

// settled is the clicked card's blocks without its buttons, with the choice line at the end.
func settled(cl click, note string) []slack.Block {
	out := make([]slack.Block, 0, len(cl.blocks)+1)
	for _, b := range cl.blocks {
		if b.BlockType() != slack.MBTAction {
			out = append(out, b)
		}
	}
	line := fmt.Sprintf("✅ %s: *%s* — <@%s>", note, chatapi.Escape(cl.label), cl.user)
	return append(out, slack.NewContextBlock("settled", slack.NewTextBlockObject(slack.MarkdownType, line, false, false)))
}
