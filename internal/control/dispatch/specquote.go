package dispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// checkSpecQuotes reads the task's owner messages (and on a later task of a split spec, those of
// the task the spec was written on) and checks the spec's quotes against them.
func (c *Conductor) checkSpecQuotes(ctx context.Context, task bookdb.BookTask, spec json.RawMessage) error {
	q := bookdb.New(c.Pool)
	events, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
	if err != nil {
		return fmt.Errorf("conductor: %w", err)
	}
	// A later task of a split spec has no request of its own: the owner's words that the spec
	// quotes were said on the task the spec was written on.
	if p, _ := lastExpansion(events); p.From != 0 && p.From != task.ID {
		from, err := q.ListTaskEvents(ctx, pgtype.Int8{Int64: p.From, Valid: true})
		if err != nil {
			return fmt.Errorf("conductor: %w", err)
		}
		events = append(from, events...)
	}
	// On a planned task the criteria quote the cards, which the owner merged as the plan.
	for _, card := range planCardsOf(events) {
		text, _ := json.Marshal(map[string]string{"text": card.ownerWords()}) //nolint:errchkjson // a string map always encodes
		events = append(events, bookdb.BookEvent{Kind: "owner_message", Payload: text})
	}
	return checkQuotes(events, spec)
}

// checkQuotes refuses a spec whose `source_quote` is not in an owner message of the task, so a
// criterion is tied to the owner's own words or is left unmarked and shows as Lead's addition
// (docs/research/task-intake.md, gap 2).
func checkQuotes(events []bookdb.BookEvent, spec json.RawMessage) error {
	var s struct {
		Criteria []struct {
			ID    string `json:"id"`
			Quote string `json:"source_quote"`
		} `json:"acceptance_criteria"`
	}
	if json.Unmarshal(spec, &s) != nil {
		return nil //nolint:nilerr // the spec was validated against its schema before this
	}
	var owner []string
	for _, e := range events {
		if e.Kind != "task_created" && e.Kind != "owner_message" {
			continue
		}
		var m struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(e.Payload, &m) == nil {
			owner = append(owner, quoteKey(m.Text))
		}
	}
	for _, c := range s.Criteria {
		if strings.TrimSpace(c.Quote) == "" {
			continue
		}
		found := false
		for _, m := range owner {
			if matchesQuote(m, c.Quote) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%s: source_quote %q is in no owner message of this task; copy the owner's words exactly or leave the quote out", c.ID, c.Quote)
		}
	}
	return nil
}

// quoteKey reduces a text to its tokens, lower-cased and single-spaced: words, numbers, the signs
// that change a value (<, >, =, %, +, ≤, ≥) and a minus before a number. A quote differs from the
// owner's message in quote marks, dashes, trailing dots or chat formatting far more often than in
// words, and none of those change what the owner said; "> 200" and "< 200" do.
func quoteKey(s string) string {
	var tokens []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			tokens = append(tokens, string(word))
			word = word[:0]
		}
	}
	runes := []rune(strings.ToLower(s))
	for i, r := range runes {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word = append(word, r)
		case strings.ContainsRune("<>=%+≤≥", r):
			flush()
			tokens = append(tokens, string(r))
		case strings.ContainsRune("-−–", r) && i+1 < len(runes) && unicode.IsDigit(runes[i+1]) && (i == 0 || !unicode.IsDigit(runes[i-1])):
			flush()
			tokens = append(tokens, "-") // a minus, not the dash of a range "1–3"
		default:
			flush()
		}
	}
	flush()
	return strings.Join(tokens, " ")
}

// minPartWords is the shortest run of words an ellipsis may leave: a run of one word matches too much.
const minPartWords = 2

// quoteParts splits a quote at an ellipsis ("...", "…") into the runs of words it shortens. A part
// too short to place is refused (nil), and so is a quote with no word at all.
func quoteParts(quote string) []string {
	var parts []string
	for p := range strings.SplitSeq(strings.ReplaceAll(quote, "...", "…"), "…") {
		if k := quoteKey(p); k != "" {
			parts = append(parts, k)
		}
	}
	if len(parts) > 1 {
		for _, p := range parts {
			if len(strings.Fields(p)) < minPartWords {
				return nil
			}
		}
	}
	return parts
}

// matchesQuote reports whether a quote is in a text. A quote quoteParts refuses (an ellipsis part
// of one word, no word at all) matches nothing.
func matchesQuote(text, quote string) bool {
	parts := quoteParts(quote)
	return len(parts) > 0 && containsInOrder(text, parts)
}

// containsInOrder reports whether every part occurs in text as whole tokens, each after the one
// before, and no negation is skipped between them: "do ... delete" is not the owner's "do not delete".
func containsInOrder(text string, parts []string) bool {
	text = " " + text + " "
	for i, p := range parts {
		j := strings.Index(text, " "+p+" ")
		if j < 0 || (i > 0 && skipsNegation(text[:j])) {
			return false
		}
		text = text[j+len(p)+1:]
	}
	return true
}

// skipsNegation reports whether text an ellipsis left out holds a negation, Russian "не" and "нет"
// included (the coverage list leaves them out: they are in almost every Russian sentence).
func skipsNegation(skipped string) bool {
	if negationIn(skipped) != "" {
		return true
	}
	for w := range strings.FieldsSeq(skipped) {
		switch w {
		case "не", "нет", "ни", "not", "no", "nor":
			return true
		}
	}
	return false
}
