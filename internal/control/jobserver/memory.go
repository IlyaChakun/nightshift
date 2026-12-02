package jobserver

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// Limits on what one result may add to the book, so a runaway agent cannot flood it.
const (
	maxNotes    = 5
	maxFindings = 200
	// noteTitleRunes of a note's text make its document title, as the migration that copied
	// the earlier notes did.
	noteTitleRunes = 80
)

// memory is the part of a role result the book keeps: findings and notes. Each element is
// validated on its own, so one bad element does not lose the others or fail the job.
type memory struct {
	Findings []json.RawMessage `json:"findings"`
	Notes    []json.RawMessage `json:"notes"`
}

type findingDoc struct {
	RuleID        string `json:"rule_id"`
	Category      string `json:"category"`
	Severity      string `json:"severity"`
	LayerCaught   string `json:"layer_caught"`
	LayerExpected string `json:"layer_expected"`
	Message       string `json:"message"`
	Location      *struct {
		Path      string      `json:"path"`
		StartLine json.Number `json:"start_line"`
		EndLine   json.Number `json:"end_line"`
	} `json:"location"`
	Fingerprint string `json:"fingerprint"`
}

type noteDoc struct {
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Source string `json:"source"`
}

// storeMemory records the findings of a role result and its notes as proposed, with the
// provenance of the job. The agent never writes to the book: the worker is not trusted, so
// every element is checked against schemas/ here. It returns how many elements it dropped.
func storeMemory(ctx context.Context, q *bookdb.Queries, v *config.Validator, job bookdb.BookJob, result json.RawMessage, checks []json.RawMessage) (dropped int, err error) {
	var m memory
	if len(result) > 0 {
		// The result schema is the runner's check; a result that holds no findings or notes
		// has nothing to store, and that is not a reason to fail the job.
		if json.Unmarshal(result, &m) != nil {
			m = memory{}
			dropped++
		}
	}
	m.Findings = append(m.Findings, checks...)
	for i, raw := range m.Findings {
		if i >= maxFindings || v.ValidateJSON(config.KindFinding, raw) != nil {
			dropped++
			continue
		}
		var f findingDoc
		if err := json.Unmarshal(raw, &f); err != nil {
			dropped++
			continue
		}
		p := bookdb.AddFindingParams{
			Tenant: job.Tenant, TaskID: job.TaskID, JobID: pgtype.Int8{Int64: job.ID, Valid: true},
			RuleID: f.RuleID, Category: f.Category, Severity: f.Severity, LayerCaught: f.LayerCaught,
			LayerExpected: pgtype.Text{String: f.LayerExpected, Valid: f.LayerExpected != ""},
			Message:       f.Message, Fingerprint: f.Fingerprint,
		}
		if f.Location != nil {
			p.Path = pgtype.Text{String: f.Location.Path, Valid: true}
			p.StartLine = findingLine(f.Location.StartLine)
			p.EndLine = findingLine(f.Location.EndLine)
		}
		if _, err := q.AddFinding(ctx, p); err != nil {
			return dropped, fmt.Errorf("jobserver: store finding: %w", err)
		}
	}
	n, err := storeNotes(ctx, q, v, job, m.Notes)
	return dropped + n, err
}

// storeNotes records the valid notes, at most maxNotes, each as a proposed note and its document.
func storeNotes(ctx context.Context, q *bookdb.Queries, v *config.Validator, job bookdb.BookJob, notes []json.RawMessage) (dropped int, err error) {
	for i, raw := range notes {
		var n noteDoc
		if i >= maxNotes || v.ValidateJSON(config.KindNote, raw) != nil || json.Unmarshal(raw, &n) != nil {
			dropped++
			continue
		}
		id, err := q.AddNote(ctx, bookdb.AddNoteParams{
			Tenant: job.Tenant, TaskID: job.TaskID, JobID: job.ID, Role: job.Role,
			Kind: n.Kind, Body: n.Text, Source: n.Source,
		})
		if err != nil {
			return dropped, fmt.Errorf("jobserver: store note: %w", err)
		}
		if err := noteDocument(ctx, q, job, id, n); err != nil {
			return dropped, err
		}
	}
	return dropped, nil
}

// noteDocument makes the note searchable as unverified: status proposed, so the doors mark it
// and no prompt takes it (design section 13). A Verifier's note may describe hidden scenarios,
// and Lead writes them, so only Lead and the Verifier may read their notes.
func noteDocument(ctx context.Context, q *bookdb.Queries, job bookdb.BookJob, id int64, n noteDoc) error {
	visibility := "all"
	if job.Role == "verifier" || job.Role == "lead" {
		visibility = "lead_verifier"
	}
	prov, err := json.Marshal(map[string]any{"task": job.TaskID, "job": job.ID, "role": job.Role, "note": id})
	if err != nil {
		return fmt.Errorf("jobserver: note document: %w", err)
	}
	if _, err := q.AddNoteDocument(ctx, bookdb.AddNoteDocumentParams{
		Tenant: job.Tenant, SourceUrl: "note:" + strconv.FormatInt(id, 10),
		Title: n.Kind + " note of " + job.Role + ": " + titleHead(n.Text), Body: n.Text + "\nSource: " + n.Source,
		Visibility: visibility, Provenance: prov,
	}); err != nil {
		return fmt.Errorf("jobserver: note document: %w", err)
	}
	return nil
}

// titleHead keeps the words of the note's first noteTitleRunes runes. It cuts only at a space,
// so a token is kept whole or left out: the masker, which runs later, needs it whole. The
// migration 00022 cuts the same way.
func titleHead(text string) string {
	r := []rune(text)
	if len(r) <= noteTitleRunes {
		return text
	}
	head := string(r[:noteTitleRunes+1])
	if i := strings.LastIndexFunc(head, unicode.IsSpace); i >= 0 {
		return head[:i]
	}
	return ""
}

// JSON Schema accepts integral decimals and exponents. Keep the finding even if
// an optional line number is outside the book's integer range.
func findingLine(raw json.Number) pgtype.Int4 {
	line, err := raw.Float64()
	if err != nil || line < 1 || line > math.MaxInt32 || math.Trunc(line) != line {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(line), Valid: true}
}
