// Package lessons indexes the factory's lesson cards (design section 28): neutral notes from
// real runs that every tenant's search finds. A card arrives only by a reviewed pull request to
// the nightshift repository; nightshift indexes the folder at start under the factory scope.
package lessons

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v3"

	"github.com/ilyachakun/nightshift/internal/knowledge/search"
)

// MaxWords caps a card's text, so a hit stays short in a prompt.
const MaxWords = 150

// Card is one lesson: what a person or an agent sees, why it happens, what fixes it and how to
// notice it early.
type Card struct {
	ID      string `yaml:"id"`
	Title   string `yaml:"title"`
	Symptom string `yaml:"symptom"`
	Cause   string `yaml:"cause"`
	Fix     string `yaml:"fix"`
	Notice  string `yaml:"notice"`
	Status  string `yaml:"status"`
}

var (
	idPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// repoLike is an owner/name or a URL: a card names no repository or site.
	repoLike = regexp.MustCompile(`(?i)\b[a-z0-9_.-]+/[a-z0-9_.-]+\b|https?://`)
	// ErrCard means a card breaks the format.
	ErrCard = errors.New("lessons: bad card")
)

// Body is the card's indexed text.
func (c Card) Body() string {
	return "Symptom: " + c.Symptom + "\nCause: " + c.Cause + "\nFix: " + c.Fix + "\nHow to notice: " + c.Notice
}

// Check refuses a card without its parts, over the word cap, or naming a repository or a site.
// Tenant and person names are checked by the repository test against the known tenants.
func (c Card) Check() error {
	switch {
	case !idPattern.MatchString(c.ID):
		return fmt.Errorf("%w: id %q is not kebab-case", ErrCard, c.ID)
	case c.Title == "" || c.Symptom == "" || c.Cause == "" || c.Fix == "" || c.Notice == "":
		return fmt.Errorf("%w: %s needs title, symptom, cause, fix and notice", ErrCard, c.ID)
	case c.Status != "active" && c.Status != "retired":
		return fmt.Errorf("%w: %s status %q, want active or retired", ErrCard, c.ID, c.Status)
	case len(strings.Fields(c.Title+" "+c.Body())) > MaxWords:
		return fmt.Errorf("%w: %s has more than %d words", ErrCard, c.ID, MaxWords)
	case repoLike.MatchString(c.Title + " " + c.Body()):
		return fmt.Errorf("%w: %s names a repository, a path with an owner or a site", ErrCard, c.ID)
	}
	return nil
}

// Load reads every `*.yaml` card of the folder, sorted by id; a missing folder has none.
func Load(fsys fs.FS) ([]Card, error) {
	names, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, fmt.Errorf("lessons: %w", err)
	}
	var out []Card
	for _, n := range names {
		raw, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, fmt.Errorf("lessons: %w", err)
		}
		var c Card
		dec := yaml.NewDecoder(strings.NewReader(string(raw)))
		dec.KnownFields(true)
		if err := dec.Decode(&c); err != nil {
			return nil, fmt.Errorf("lessons: %s: %w", n, err)
		}
		if err := c.Check(); err != nil {
			return nil, err
		}
		if strings.TrimSuffix(path.Base(n), ".yaml") != c.ID {
			return nil, fmt.Errorf("%w: %s holds id %s", ErrCard, n, c.ID)
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Card) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// Kind and source prefix of a lesson document.
const (
	Kind         = "learning"
	sourcePrefix = "lesson:"
)

// Index brings the factory scope of the index in line with the cards, in one transaction: a new
// or changed active card gets a new document and supersedes the old one; a retired or removed
// card's document is superseded. An unchanged card is left as it is, so a restart writes nothing.
func Index(ctx context.Context, pool *pgxpool.Pool, cards []Card) (added, dropped int, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Two starts at once would each insert a card and miss the other's row: one at a time.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('nightshift.lessons'))`); err != nil {
			return err
		}
		current, err := activeLessons(ctx, tx)
		if err != nil {
			return err
		}
		keep := map[string]bool{}
		for _, c := range cards {
			src := sourcePrefix + c.ID
			if c.Status != "active" {
				continue
			}
			keep[src] = true
			if text, ok := current[src]; ok && text == c.Title+"\n"+c.Body() {
				continue
			}
			if err := replace(ctx, tx, src, c); err != nil {
				return err
			}
			added++
		}
		dropped, err = dropOthers(ctx, tx, current, keep)
		return err
	})
	if err != nil {
		return 0, 0, fmt.Errorf("lessons: index: %w", err)
	}
	return added, dropped, nil
}

// dropOthers supersedes the active lessons whose card is gone or retired.
func dropOthers(ctx context.Context, tx pgx.Tx, current map[string]string, keep map[string]bool) (int, error) {
	n := 0
	for src := range current {
		if keep[src] {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE book.documents SET status = 'superseded' WHERE tenant = $1 AND kind = $2 AND source_url = $3 AND status = 'active'`, search.FactoryScope, Kind, src); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// activeLessons maps the source of each active lesson document to its title and body.
func activeLessons(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := tx.Query(ctx, `SELECT source_url, title || E'\n' || body FROM book.documents WHERE tenant = $1 AND kind = $2 AND status = 'active'`, search.FactoryScope, Kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	current := map[string]string{}
	for rows.Next() {
		var src, text string
		if err := rows.Scan(&src, &text); err != nil {
			return nil, err
		}
		current[src] = text
	}
	return current, rows.Err()
}

// replace adds the card's document and supersedes the earlier one of the same source.
func replace(ctx context.Context, tx pgx.Tx, src string, c Card) error {
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO book.documents (tenant, kind, source_url, title, body, quoted_at)
		VALUES ($1, $2, $3, $4, $5, now()) RETURNING id`, search.FactoryScope, Kind, src, c.Title, c.Body()).Scan(&id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE book.documents SET status = 'superseded', superseded_by = $4
		WHERE tenant = $1 AND kind = $2 AND source_url = $3 AND status = 'active' AND id <> $4`, search.FactoryScope, Kind, src, id)
	return err
}
