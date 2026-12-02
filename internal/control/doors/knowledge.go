package doors

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/knowledge/memory"
	"github.com/ilyachakun/nightshift/internal/knowledge/search"
)

// Book events of the door's read tools: who read what, with the words asked.
const (
	EventSearched   = "door_searched"
	EventMemoryRead = "door_memory_read"
)

// Search limits of the door: a client asks for at most MaxFound hits.
const (
	DefaultFound = 5
	MaxFound     = 10
)

// Found is one search hit as a door shows it: masked, with a quote of at most search.QuoteLen
// characters, and Unverified when an agent wrote it and no person approved it.
type Found struct {
	Title      string    `json:"title"`
	Kind       string    `json:"kind"`
	Source     string    `json:"source"`
	Date       time.Time `json:"date"`
	Quote      string    `json:"quote"`
	Unverified bool      `json:"unverified"`
}

// Search finds the tenant's documents for a door (K4): the tenant is the door's, the reader is
// search.ReaderDoor (visibility all, task, task_outcome, note and learning only), the text is masked, and the
// call is a book event with the actor and the words.
func (d *Doors) Search(ctx context.Context, t config.Tenant, words string, kinds []string, limit int, source string) ([]Found, error) {
	words = strings.TrimSpace(words)
	if words == "" {
		return nil, fmt.Errorf("%w: say what to look for", ErrDoor)
	}
	if limit <= 0 {
		limit = DefaultFound
	}
	if limit > MaxFound {
		return nil, fmt.Errorf("%w: at most %d hits, asked %d", ErrDoor, MaxFound, limit)
	}
	m := d.masker()
	hits, err := (&search.Index{Pool: d.Pool, Mask: m.String}).Read(ctx, search.ReaderDoor, t.Name, words, kinds, limit)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDoor, err)
	}
	out := make([]Found, 0, len(hits))
	for _, h := range hits {
		out = append(out, Found{Title: h.Title, Kind: h.Kind, Source: h.Source, Date: h.QuotedAt, Quote: h.Quote, Unverified: h.Status == "proposed"})
	}
	err = d.readEvent(ctx, t, EventSearched, source, map[string]any{"words": m.String(words), "kinds": kinds, "limit": limit, "found": len(out)})
	return out, err
}

// Fact is one entry of the project memory page as a door shows it. A zero Expires means the
// owner pinned it.
type Fact struct {
	Key     string    `json:"key"`
	Text    string    `json:"text"`
	Source  string    `json:"source"`
	Expires time.Time `json:"expires,omitzero"`
}

// Memory returns the tenant's project memory page as chat shows it: the entries that have not
// expired, masked. The read is a book event; the door never writes the page.
func (d *Doors) Memory(ctx context.Context, t config.Tenant, source string) ([]Fact, error) {
	page, err := memory.Store{Pool: d.Pool}.Read(ctx, t.Name)
	if err != nil {
		return nil, fmt.Errorf("doors: %w", err)
	}
	m := d.masker()
	live := LiveEntries(page.Entries, time.Now())
	out := make([]Fact, 0, len(live))
	for _, e := range live {
		out = append(out, Fact{Key: m.String(e.Key), Text: m.String(e.Text), Source: m.String(e.Source), Expires: e.ExpiresAt})
	}
	err = d.readEvent(ctx, t, EventMemoryRead, source, map[string]any{"revision": page.Revision, "entries": len(out)})
	return out, err
}

// LiveEntries are the entries of a memory page that have not expired at now; a pinned entry
// never expires.
func LiveEntries(entries []memory.Entry, now time.Time) []memory.Entry {
	out := make([]memory.Entry, 0, len(entries))
	for _, e := range entries {
		if e.ExpiresAt.IsZero() || !e.ExpiresAt.Before(now) {
			out = append(out, e)
		}
	}
	return out
}

// readEvent records a door read on the tenant, without a task.
func (d *Doors) readEvent(ctx context.Context, t config.Tenant, kind, source string, payload map[string]any) error {
	actor := source
	if owner, err := ownerOf(t); err == nil {
		actor += ":" + owner
	}
	payload["source"] = source
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("doors: %w", err)
	}
	if _, err := bookdb.New(d.Pool).AppendEvent(ctx, bookdb.AppendEventParams{Tenant: t.Name, Kind: kind, Actor: actor, Payload: body}); err != nil {
		return fmt.Errorf("doors: %w", err)
	}
	return nil
}

// masker is the outbox's masker, or a default one without an outbox.
func (d *Doors) masker() *mask.Masker {
	if d.Outbox != nil && d.Outbox.Mask != nil {
		return d.Outbox.Mask
	}
	return mask.NewMasker()
}
