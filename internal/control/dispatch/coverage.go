package dispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// maxCoverageMisses keeps the note short; the owner needs the first few, not a list.
const maxCoverageMisses = 6

var (
	numberRe = regexp.MustCompile(`\d+(?:[.,]\d+)*%?`)
	quotedRe = regexp.MustCompile("[\"«“`]([^\"»”`\\n]{2,40})[\"»”`]")
	// codeLikeRe finds identifiers and codes: a letter-led token with a digit, underscore, dot or
	// slash inside, ALLCAPS words and camelCase words. A plain capitalised word is not one: it is
	// too often just the start of a sentence.
	codeLikeRe = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*(?:[0-9]|[_/][A-Za-z0-9]|\.[A-Za-z0-9])[A-Za-z0-9_./-]*|\b[A-Z]{2,}[0-9]*\b|\b[a-z]+[A-Z][A-Za-z]+\b`)
	// negations a spec must keep: an owner's limit that never reaches the spec is the commonest drop.
	negations = map[string]bool{
		"never": true, "without": true, "don't": true, "dont": true, "без": true, "нельзя": true, "никогда": true,
	}
	urlRe = regexp.MustCompile(`https?://\S+`)
	// refRe is a reference to a pull request, an issue or a task: "#15", "acme/web#15", "PR 15",
	// "task 1030", "задача 1030". The owner names it to point at context, not as a value the spec
	// must carry (N17: "15" and "1030" sent a finished spec back in a live run).
	// Go's \b knows only ASCII letters, so the Russian words have a letter check in front.
	// Only spaces and tabs may stand between the word and the number, never a line break.
	refRe = regexp.MustCompile(`(?i)(?:[\w.-]+/[\w.-]+)?#\d+\b|\b(?:pr|pull request|issue|task)[ \t]*#?\d+\b|(?:^|[^\pL])(?:задач[аиеуы]?|пр)[ \t]*[#№]?[ \t]*\d+`)
	// pointerRe is a pointer into a document or the spec rather than a value: "AC-4", "T-1",
	// "option 2", "вариант 1", "phase 1", "фазу 1", "section 1.2", "разделом 1.2", "item 3",
	// "пункт 3". A phase, section or item number points at where the work is described; a step
	// number ("step 0.1.4") names the work itself and stays checked. The word stands alone: a
	// name such as "phase2_rollout" keeps its number. A live run of 2026-12-02 sent finished
	// specs back for "AC-4", "фазу 1" and "разделу 1.2".
	pointerRe = regexp.MustCompile(`(?i)\b(?:AC|T|HS)-\d+\b|(?:^|[^\pL\pN_])(?:options?|вариант(?:ом|ам|а|е|у|ы)?|phases?|фаз(?:ами|ой|ам|а|е|у|ы)?|sections?|раздел(?:ом|ам|а|е|у|ы)?|items?|пункт(?:ом|ам|а|е|у|ы)?)[ \t]+[#№]?\d+(?:\.\d+)*(?:$|[^\pL\pN_])`)
	// readmeRe is a section of the README named as context: "section 1.2 of the README",
	// "разделе 1.2 README", "README 1.2". Only the README: another file beside a section number
	// may be the file to change ("rewrite section 2 of docs/install.md"), and a number after a
	// file may be a version ("CHANGELOG.md 1.4.0"). Applied before pointerRe. A live run of
	// 2026-12-02 sent a finished spec back for "README" and "1.2".
	readmeRe = regexp.MustCompile(`(?:^|[^\pL\pN_])(?i:sections?|раздел(?:ом|ам|а|е|у|ы)?)[ \t]+§?\d+(?:\.\d+)*[ \t]+(?:(?i:of)[ \t]+(?:(?i:the)[ \t]+)?|в[ \t]+)?README(?:\.md)?\b|\bREADME(?:\.md)?[ \t]+§?[ \t]*\d+(?:\.\d+)+\b`)
	// bareAnswerRe is an owner message that only picks an option ("2", "option 2").
	bareAnswerRe = regexp.MustCompile(`^[^\pL\pN]*(?:option\s*|вариант\s*)?\d+[^\pL\pN]*$`)
)

// normNumber drops a thousands separator so "1,000" and "1000" match.
func normNumber(n string) string {
	return thousandsRe.ReplaceAllString(n, "$1$2")
}

var thousandsRe = regexp.MustCompile(`(\d),(\d{3})\b`)

// commonAbbreviation are dotted words and acronyms that are not names: "PR" is how the owner
// says "the pull request".
var commonAbbreviation = map[string]bool{"e.g": true, "i.e": true, "a.m": true, "p.m": true, "pr": true, "mvp": true}

// specFields are the spec's own keys: an owner who asks for "adr_paths" means the field, which the
// spec carries as its values, not as the word.
// Only the fields whose values specHaystack reads are listed.
var specFields = map[string]bool{
	"non_goals": true, "prd_path": true, "adr_paths": true, "acceptance_criteria": true, "source_quote": true,
}

// coverageMisses lists what the owner wrote that the spec leaves out: each number, each name or code,
// and a negation when the spec has no out-of-scope entry and no negation of its own. It is a floor,
// not a net: word matching cannot see a changed meaning, and it can raise a false alarm when the
// spec writes a number as a word (docs/research/safety-nets.md, N5).
func coverageMisses(owner []string, spec json.RawMessage) []string {
	have, nonGoals, ok := specHaystack(spec)
	if !ok {
		return nil
	}
	haveNumbers := map[string]bool{}
	for _, n := range numberRe.FindAllString(have, -1) {
		haveNumbers[n] = true
	}
	var misses []string
	seen := map[string]bool{}
	miss := func(what string) {
		if k := normalize(what); !seen[k] && len(misses) < maxCoverageMisses {
			seen[k] = true
			misses = append(misses, what)
		}
	}
	var kept, quoted []string
	for _, m := range owner {
		if !bareAnswerRe.MatchString(m) {
			m = urlRe.ReplaceAllString(m, " ")
			quoted = append(quoted, m) // a quoted phrase keeps its references: the spec may quote it whole
			kept = append(kept, pointerRe.ReplaceAllString(readmeRe.ReplaceAllString(refRe.ReplaceAllString(m, " "), " "), " "))
		}
	}
	text := strings.Join(kept, "\n")
	// A number inside an identifier ("report_v2", "go1.25") belongs to the name, not to the numbers.
	for _, n := range numberRe.FindAllString(normNumber(codeLikeRe.ReplaceAllString(text, " ")), -1) {
		if !haveNumbers[n] {
			miss(n)
		}
	}
	for _, m := range codeLikeRe.FindAllString(text, -1) {
		m = strings.TrimRight(m, ".-/")
		if m != "" && !commonAbbreviation[strings.ToLower(m)] && !specFields[strings.ToLower(m)] && !strings.Contains(have, normalize(m)) {
			miss(m)
		}
	}
	for _, m := range quotedRe.FindAllStringSubmatch(strings.Join(quoted, "\n"), -1) {
		if !quoteCovered(m[1], have) {
			miss(m[1])
		}
	}
	if word := negationIn(text); word != "" && nonGoals == 0 && negationIn(have) == "" {
		miss("a limit you stated (\"" + word + "\")")
	}
	return misses
}

// quoteCovered reports whether a phrase the owner quoted is in the spec: whole, or word by word,
// where a word of five letters or more matches a spec word that starts with its stem (all but its
// last two letters), and a shorter word or a number matches only a whole spec word. So a Russian
// phrase in another case still matches its source quote ("Состояние системы" and
// "На «Состоянии системы»"), while "read-only" never matches inside "already commonly".
func quoteCovered(phrase, have string) bool {
	phrase = normalize(phrase)
	if strings.Contains(have, phrase) {
		return true
	}
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	haveWords := split(have)
	words := split(phrase)
	for _, w := range words {
		r := []rune(w)
		stem, whole := w, len(r) < 5 || strings.IndexFunc(w, unicode.IsLetter) < 0
		if !whole {
			stem = string(r[:max(4, len(r)-2)])
		}
		if !slices.ContainsFunc(haveWords, func(h string) bool {
			if whole {
				return h == w
			}
			return strings.HasPrefix(h, stem)
		}) {
			return false
		}
	}
	return len(words) > 0
}

// specHaystack joins the parts of a spec that carry the owner's words, normalised, and counts its
// non-goals. ok is false when the spec does not parse.
func specHaystack(spec json.RawMessage) (have string, nonGoals int, ok bool) {
	var s struct {
		Title    string   `json:"title"`
		Goal     string   `json:"goal"`
		NonGoals []string `json:"non_goals"`
		PRD      string   `json:"prd_path"`
		ADRs     []string `json:"adr_paths"`
		Criteria []struct {
			Given, When, Then string
			Quote             string `json:"source_quote"`
		} `json:"acceptance_criteria"`
		Tasks []struct{ Title, Repo string } `json:"tasks"`
	}
	if json.Unmarshal(spec, &s) != nil {
		return "", 0, false
	}
	parts := append([]string{s.Title, s.Goal, s.PRD}, s.NonGoals...)
	parts = append(parts, s.ADRs...)
	for _, c := range s.Criteria {
		parts = append(parts, c.Given, c.When, c.Then, c.Quote)
	}
	for _, t := range s.Tasks {
		parts = append(parts, t.Title, t.Repo)
	}
	have = normNumber(normalize(strings.Join(parts, " ")))
	return have, len(s.NonGoals), true
}

// negationIn returns the first negation word of a text, or "".
func negationIn(text string) string {
	if strings.Contains(strings.ToLower(text), "do not") {
		return "do not"
	}
	for _, f := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		isWord := (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'а' && r <= 'я')
		return !isWord && r != '\'' && r != '’'
	}) {
		if negations[strings.ReplaceAll(f, "’", "'")] {
			return f
		}
	}
	return ""
}

// ownerTexts are the owner's messages of a task, oldest first.
func ownerTexts(events []bookdb.BookEvent) []string {
	var out []string
	for _, e := range events {
		if e.Kind != "task_created" && e.Kind != "owner_message" {
			continue
		}
		var m struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(e.Payload, &m) == nil {
			out = append(out, m.Text)
		}
	}
	return out
}

var (
	// optionLineRe is an option line of a Lead card (replyWithOptions): "1. Keep the cap".
	optionLineRe = regexp.MustCompile(`(?m)^([1-9])\. `)
	// leadingPickRe is an answer that starts with an option's number: "1, PDF not needed", "2 — yes".
	// A section number ("1.2") or a longer number ("15") is not a pick.
	leadingPickRe = regexp.MustCompile(`^[^\pL\pN]*([1-9])(?:$|[^\pN.,]|[.,](?:[^\pN]|$))`)
)

// ownerAnswers are ownerTexts with the option number taken out of each answer to a Lead card with
// options: "1, PDF not needed" picks option 1, and the spec need not carry the 1. A short answer
// ("go with 2", at most three words) loses its number too. Only a number up to the card's option
// count is a pick (N19 live check, 2026-12-03: the answer "1" to a card went back as a miss).
func ownerAnswers(events []bookdb.BookEvent) []string {
	var out []string
	options := 0
	for _, e := range events {
		var m struct {
			Text string `json:"text"`
		}
		switch e.Kind {
		case "task_created":
			options = 0
		case eventLeadReply:
			options = 0
			if json.Unmarshal(e.Payload, &m) == nil {
				for _, o := range optionLineRe.FindAllStringSubmatch(m.Text, -1) {
					options = max(options, int(o[1][0]-'0'))
				}
			}
			continue
		case "owner_message":
		default:
			continue
		}
		if json.Unmarshal(e.Payload, &m) != nil {
			continue
		}
		out = append(out, withoutPick(m.Text, options))
	}
	return out
}

// withoutPick removes the option number an answer picks, when it is one of options.
func withoutPick(text string, options int) string {
	if options == 0 {
		return text
	}
	if m := leadingPickRe.FindStringSubmatchIndex(text); m != nil && int(text[m[2]]-'0') <= options {
		return text[:m[2]] + text[m[3]:]
	}
	if nums := numberRe.FindAllStringIndex(text, -1); len(nums) == 1 && len(strings.Fields(text)) <= 3 {
		if n := text[nums[0][0]:nums[0][1]]; len(n) == 1 && int(n[0]-'0') <= options && n != "0" {
			return text[:nums[0][0]] + text[nums[0][1]:]
		}
	}
	return text
}

// coverageStep checks a finished spec against the owner's words. The first miss sends the reply back
// to Lead with the list; a second one passes and the owner's card carries the list, so a false alarm
// never blocks a spec twice. It returns the note for the card and whether the reply went back.
func (c *Conductor) coverageStep(ctx context.Context, task bookdb.BookTask, job bookdb.BookJob, spec json.RawMessage) (note string, back bool, err error) {
	events, err := bookdb.New(c.Pool).ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
	if err != nil {
		return "", false, fmt.Errorf("conductor: %w", err)
	}
	cards := planCardsOf(events)
	// On a planned task the owner's words are checked without the card tags they name, and every
	// card criterion must be quoted too (ADR 0031): card mode adds a check, it drops none.
	misses := append(cardMisses(cards, spec), coverageMisses(withoutCardRefs(ownerAnswers(events), cards), spec)...)
	// A line per run: a check that finds nothing prints nothing else, and a missing line would mean it never ran.
	c.log().InfoContext(ctx, "spec coverage checked", "task", task.ID, "misses", len(misses))
	if len(misses) == 0 {
		return "", false, nil
	}
	list := strings.Join(misses, "; ")
	if softRejectionsAfterOwner(events) < 1 {
		if cards != nil {
			return "", true, c.sendReplyBackSoft(ctx, task, job, fmt.Errorf("the plan cards and the owner's words have parts the spec does not carry: %s. Give each card criterion its own criterion with the card's words as source_quote, and cover each of the owner's words in a criterion or in non_goals", list))
		}
		return "", true, c.sendReplyBackSoft(ctx, task, job, fmt.Errorf("the owner's message has words the spec does not carry: %s. Cover each in a criterion or in non_goals, or ask the owner one question about it; if the owner changed their mind later, say so in the goal", list))
	}
	return "\n\nNot found in the spec: " + list + ". Check that nothing you wrote was dropped.", false, nil
}

// sendReplyBackSoft sends a reply back for the coverage check. It is recorded as a soft rejection:
// it never uses up the one correction that the other checks get, and it never ends the job.
func (c *Conductor) sendReplyBackSoft(ctx context.Context, task bookdb.BookTask, job bookdb.BookJob, why error) error {
	return c.sendBackSoft(ctx, task, job, why, false)
}

// sendBackSoft is sendReplyBackSoft for either soft check: paths marks a send-back of the basis-path
// check, which has its own count, so neither check uses up the other's one correction.
func (c *Conductor) sendBackSoft(ctx context.Context, task bookdb.BookTask, job bookdb.BookJob, why error, paths bool) error {
	q := bookdb.New(c.Pool)
	payload, _ := json.Marshal(map[string]any{"text": why.Error(), "soft": true, "paths": paths}) //nolint:errchkjson // a string map always encodes
	// A job event: a repeated consumption of this job writes it once and does not count it again.
	if err := recordJobEvent(ctx, q, task, job.ID, eventLeadRejected, "system", payload); err != nil {
		return err
	}
	_, err := q.ConsumeJob(ctx, job.ID)
	return ignoreNoRows(err)
}

// isSoft reports whether a rejection event came from the coverage check.
func isSoft(e bookdb.BookEvent) bool {
	var p struct {
		Soft bool `json:"soft"`
	}
	return json.Unmarshal(e.Payload, &p) == nil && p.Soft
}

// softRejectionsAfterOwner counts the coverage send-backs since the owner's last message.
func softRejectionsAfterOwner(events []bookdb.BookEvent) int {
	n := 0
	for _, e := range slices.Backward(events) {
		switch {
		case e.Kind == "task_created" || e.Kind == "owner_message" || e.Kind == eventResearchRequested:
			return n
		case e.Kind == eventLeadRejected && isSoft(e) && !isPathRejection(e):
			n++
		}
	}
	return n
}
