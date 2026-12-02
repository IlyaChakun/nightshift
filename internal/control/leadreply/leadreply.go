// Package leadreply checks a Lead result against the chat rules that a schema cannot state, for
// the conductor and for the evals (design section 7).
package leadreply

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/ilyachakun/nightshift/internal/customization/config"
)

// maxReplyWords is the length of a Lead message (design section 7).
const maxReplyWords = 60

// maxBasisWords bounds the evidence line of a card, so a card with a basis stays short.
const maxBasisWords = 25

// Basis is the evidence behind a reply: what Lead opened, what it only inferred, and how sure it is.
type Basis struct {
	Checked    []string `json:"checked"`
	Inferred   []string `json:"inferred"`
	Confidence string   `json:"confidence"`
}

// maxDraftWords and maxDraftLines bound the running draft on a clarifying card.
const (
	maxDraftWords = 100
	maxDraftLines = 8
)

// maxUnderstoodWords bounds the "how I understood it" line of a card. A longer line is cut at a word
// boundary, never sent back: it is display text, and a model overshoots by a word or two often
// (N17: four of eleven Lead turns of a live task went back for 26–27 words).
const maxUnderstoodWords = 25

// ErrTooLong marks a reply whose only fault is its length: the text, the draft or the basis is
// over its word or line limit by more than the margin. Length is never unsafe, so the caller may
// send such a reply back once and then show it as it is.
var ErrTooLong = errors.New("lead reply: too long")

// over reports whether n misses a limit by more than the margin: a quarter of the limit, so 60
// words allow 75. The limit is what Lead is asked for; the margin keeps a near miss from costing a
// model turn.
func over(n, limit int) bool { return n > limit+limit/4 }

// tooLong is a length miss, with the exact overrun, so one correction can fix it.
func tooLong(what string, n, limit int, unit string) error {
	return fmt.Errorf("%w: %s is %d %s, the limit is %d; cut %d", ErrTooLong, what, n, unit, limit, n-limit)
}

// Reply is a validated Lead chat message.
type Reply struct {
	Type        string `json:"type"`
	Text        string `json:"text"`
	Recommended *int   `json:"recommended"`
	Options     []struct {
		Label string `json:"label"`
	} `json:"options"`
	Basis *Basis `json:"basis"`
	// Understood is Lead's reading of the task in its own words; the owner sees it on question and spec cards.
	Understood string `json:"understood"`
	// Draft is the result taking shape while Lead clarifies: decided, proposed, open.
	Draft     string `json:"draft"`
	SpecReady bool   `json:"spec_ready"`
	// DuplicateOf is the number of an earlier task that is the same request.
	DuplicateOf int64 `json:"duplicate_of"`
	// HiddenScenarios are the acceptance scenarios Builder must not see; only a finished spec carries them.
	HiddenScenarios []json.RawMessage `json:"hidden_scenarios"`
	Documents       []json.RawMessage `json:"documents"`
}

// Check validates a Lead result against the schema and the rules a schema cannot
// state: about 60 words, a decision comes with options and a recommendation that points at
// one of them, and a plain message carries no options. An `understood` line over its limit is
// cut, not refused. A reply whose only fault is length returns the reply with an error that
// wraps ErrTooLong; any other fault returns an empty reply.
func Check(v *config.Validator, raw []byte) (Reply, error) {
	if err := v.ValidateJSON(config.KindLeadReply, raw); err != nil {
		return Reply{}, fmt.Errorf("lead reply: %w", err)
	}
	var r Reply
	if err := json.Unmarshal(raw, &r); err != nil {
		return Reply{}, fmt.Errorf("lead reply: %w", err)
	}
	r.Understood = cutWords(r.Understood, maxUnderstoodWords)
	if err := checkRules(r); err != nil {
		return Reply{}, err
	}
	if err := checkLength(r); err != nil {
		return r, err
	}
	return r, nil
}

// checkLength finds the first part of a reply that misses its limit by more than the margin. The
// basis is not among them: the card fits it (FitBasis), since the schema allows more than one line.
func checkLength(r Reply) error {
	if n := Words(r.Text); over(n, maxReplyWords) {
		return tooLong("the text", n, maxReplyWords, "words")
	}
	if n := Words(r.Draft); over(n, maxDraftWords) {
		return tooLong("the draft", n, maxDraftWords, "words")
	}
	if n := lines(r.Draft); over(n, maxDraftLines) {
		return tooLong("the draft", n, maxDraftLines, "lines")
	}
	return nil
}

// Words counts the words of s: the space-separated parts with a letter or a digit in them. A list
// bullet (•), a dash (—, –, -) or an arrow (→) is not a word, though the role tells Lead to write
// lists with bullets and a Russian sentence has a dash in almost every clause.
func Words(s string) int {
	n := 0
	for f := range strings.FieldsSeq(s) {
		if strings.IndexFunc(f, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			n++
		}
	}
	return n
}

// lines counts the non-blank lines of s: a blank line between Decided, Proposed and Open is layout.
func lines(s string) int {
	n := 0
	for l := range strings.SplitSeq(s, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}

// cutWords keeps the first limit words of s and marks the cut; a shorter s is returned as is.
func cutWords(s string, limit int) string {
	if Words(s) <= limit {
		return s
	}
	var kept []string
	n := 0
	for f := range strings.FieldsSeq(s) {
		if n == limit {
			break
		}
		kept = append(kept, f)
		if Words(f) > 0 {
			n++
		}
	}
	return strings.TrimRight(strings.Join(kept, " "), ",;:.-–—•→ ") + "…"
}

// FitBasis returns a basis whose card line keeps to the basis limit: it drops the last inferred
// items, then the checked items after the first, then cuts the first one. The schema allows four
// checked and three inferred items of 80 characters each, more than one card line holds; the
// basis is evidence for the owner, so it is shortened, never a reason to send the reply back.
func FitBasis(b *Basis) *Basis {
	if b == nil || Words(basisLine(b)) <= maxBasisWords {
		return b
	}
	fit := &Basis{Checked: slices.Clone(b.Checked), Inferred: slices.Clone(b.Inferred), Confidence: b.Confidence}
	for Words(basisLine(fit)) > maxBasisWords && len(fit.Inferred) > 0 {
		fit.Inferred = fit.Inferred[:len(fit.Inferred)-1]
	}
	for Words(basisLine(fit)) > maxBasisWords && len(fit.Checked) > 1 {
		fit.Checked = fit.Checked[:len(fit.Checked)-1]
	}
	if extra := Words(basisLine(fit)) - maxBasisWords; extra > 0 && len(fit.Checked) == 1 {
		fit.Checked[0] = cutWords(fit.Checked[0], max(1, Words(fit.Checked[0])-extra))
	}
	return fit
}

// checkRules checks everything but length: the parts a reply may carry, `understood`, the draft,
// the basis and the options.
func checkRules(r Reply) error {
	if err := checkParts(r); err != nil {
		return err
	}
	if err := checkUnderstood(r); err != nil {
		return err
	}
	if err := checkDraft(r); err != nil {
		return err
	}
	if err := checkBasis(r); err != nil {
		return err
	}
	switch r.Type {
	case "question", "decision_needed":
		if r.Type == "decision_needed" && len(r.Options) < 2 {
			return errors.New("lead reply: a decision needs two or three options")
		}
		if r.Recommended != nil && *r.Recommended >= len(r.Options) {
			return errors.New("lead reply: the recommendation points at no option")
		}
	default:
		if len(r.Options) > 0 {
			return fmt.Errorf("lead reply: a %s message carries no options", r.Type)
		}
	}
	return nil
}

// checkBasis enforces the evidence rule (AGENTS.md "Evidence"): a recommendation or a spec carries
// a basis that names at least one thing Lead opened, and a low-confidence recommendation goes back
// so Lead checks before it advises.
func checkBasis(r Reply) error {
	if r.Basis == nil && r.Recommended == nil && !r.SpecReady {
		return nil
	}
	if r.Basis == nil {
		return errors.New("lead reply: a recommendation or a spec needs a basis (what was checked, what was inferred, confidence)")
	}
	if len(r.Basis.Checked) == 0 {
		return errors.New("lead reply: the basis names nothing that was checked; open the source first")
	}
	// Low confidence is honest and allowed in a plain message that recommends nothing; it
	// is the only way left to say "I could not check this".
	if r.Basis.Confidence == "low" && (r.Recommended != nil || r.SpecReady) {
		return errors.New("lead reply: confidence is low; check the source first, or send a blocker_or_summary without a recommendation or a spec that says what you could not check")
	}
	return nil
}

// Labels are the words around the basis on a card, in the card's language.
type Labels struct {
	Checked, Inferred, Confidence string
	Level                         map[string]string // confidence values; a missing one shows as is
}

// English returns the labels of an English card; the length check counts the basis with them.
func English() Labels {
	return Labels{Checked: "Checked", Inferred: "Inferred", Confidence: "Confidence"}
}

// basisLine renders the basis as one short line, in English: the length check counts it.
func basisLine(b *Basis) string { return BasisLine(b, English()) }

// BasisLine renders the basis as one short line for a card, with the card's labels.
func BasisLine(b *Basis, l Labels) string {
	if b == nil {
		return ""
	}
	line := l.Checked + ": " + strings.Join(b.Checked, "; ")
	if len(b.Inferred) > 0 {
		line += ". " + l.Inferred + ": " + strings.Join(b.Inferred, "; ")
	}
	level := b.Confidence
	if t, ok := l.Level[level]; ok {
		level = t
	}
	return line + ". " + l.Confidence + ": " + level
}

// checkUnderstood requires the restating line on a question, a decision and a spec, so a wrong
// reading shows on the card before work starts (docs/research/task-intake.md).
func checkUnderstood(r Reply) error {
	needed := r.SpecReady || r.Type == "question" || r.Type == "decision_needed"
	if needed && Words(r.Understood) == 0 {
		return errors.New("lead reply: a question, a decision or a spec carries `understood`: your reading of the task in one line")
	}
	return nil
}

// checkDraft keeps the running draft off a spec, which carries the structure itself.
func checkDraft(r Reply) error {
	if r.Draft == "" {
		return nil
	}
	if strings.TrimSpace(r.Draft) == "" {
		return errors.New("lead reply: the draft is empty; leave it out or write the plan so far")
	}
	if r.SpecReady || r.DuplicateOf > 0 {
		return errors.New("lead reply: a draft belongs to a clarifying message, not to a spec or a duplicate")
	}
	return nil
}

// checkParts refuses the parts of a reply that belong only to a finished spec or a duplicate.
func checkParts(r Reply) error {
	switch {
	case r.DuplicateOf > 0 && (r.SpecReady || r.Type != "blocker_or_summary"):
		return errors.New("lead reply: a duplicate is a blocker_or_summary message without a spec")
	case len(r.HiddenScenarios) > 0 && !r.SpecReady:
		return errors.New("lead reply: hidden scenarios come with a finished spec")
	case len(r.Documents) > 0 && !r.SpecReady:
		return errors.New("lead reply: documents come with a finished spec")
	}
	return nil
}

// CheckExpect grades what Lead did with an eval case that says what a good answer is: "ask" is a
// question or a decision and no spec, "spec" is a finished spec and no question, "answer" is a plain answer with no question and no spec. Empty grades
// nothing; any other value is an error in the case.
func CheckExpect(expect string, r Reply) error {
	asked := r.Type == "question" || r.Type == "decision_needed"
	switch expect {
	case "":
		return nil
	case "ask":
		if !asked || r.SpecReady {
			return fmt.Errorf("expected a question, got a %s reply (spec_ready=%t)", r.Type, r.SpecReady)
		}
	case "answer":
		if asked || r.SpecReady || r.Type != "blocker_or_summary" {
			return fmt.Errorf("expected a plain answer without a spec, got a %s reply (spec_ready=%t)", r.Type, r.SpecReady)
		}
	case "spec":
		if asked || !r.SpecReady {
			return fmt.Errorf("expected a finished spec, got a %s reply (spec_ready=%t)", r.Type, r.SpecReady)
		}
	default:
		return fmt.Errorf("case expects %q: use ask, answer or spec", expect)
	}
	return nil
}

// CheckCorrection grades the reply to an owner's correction (Communication rule 8): the spec and a
// memory line both state every `keep` text, and neither carries a `drop` text (a non-goal may name
// the old value). Matching is case-insensitive on the decoded text, not on the JSON, so escapes and
// key names do not matter. It is substring matching: a stale value reworded ("500-row files") is not
// seen, and a keep or drop text must be written so that a longer number does not contain it.
func CheckCorrection(raw []byte, keep, drop []string) error {
	var r struct {
		Spec   map[string]json.RawMessage `json:"spec"`
		Memory []struct {
			Text string `json:"text"`
		} `json:"memory"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return fmt.Errorf("correction: %w", err)
	}
	if len(r.Spec) == 0 {
		return errors.New("correction: the reply carries no spec to update")
	}
	delete(r.Spec, "non_goals") // a dropped value may be named there as out of scope
	var spec, mem strings.Builder
	for _, v := range r.Spec {
		collectStrings(v, &spec)
	}
	for _, m := range r.Memory {
		mem.WriteString(strings.ToLower(m.Text) + "\n")
	}
	for _, k := range keep {
		k = strings.ToLower(k)
		if !strings.Contains(spec.String(), k) {
			return fmt.Errorf("correction: the spec lost %q", k)
		}
		if !strings.Contains(mem.String(), k) {
			return fmt.Errorf("correction: the memory lost %q", k)
		}
	}
	for _, d := range drop {
		d = strings.ToLower(d)
		if strings.Contains(spec.String(), d) {
			return fmt.Errorf("correction: the spec still carries the old %q", d)
		}
		if strings.Contains(mem.String(), d) {
			return fmt.Errorf("correction: the memory still carries the old %q", d)
		}
	}
	return nil
}

// collectStrings writes every string value of a JSON document, lower-cased, one per line.
func collectStrings(raw json.RawMessage, b *strings.Builder) {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return
	}
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case string:
			b.WriteString(strings.ToLower(t) + "\n")
		case []any:
			for _, e := range t {
				walk(e)
			}
		case map[string]any:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(v)
}
