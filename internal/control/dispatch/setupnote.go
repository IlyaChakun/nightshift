package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/assurance/policy"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/execution/jobsapi"
)

// projectSetup is what Lead must know before it plans a code step: which paths Builder's patch may
// not touch and which tools the project pins. Builder learns both only when it is rejected or finds
// no compiler (live run of 2026-12-02), so Lead puts the owner's part of the work first.
type projectSetup struct {
	protected []string
	tools     []string
	con       *policy.Constitution
}

// setupOf reads the project file and mise.toml at the base commit. A project file that does not
// parse still yields the built-in paths, which hold in every project.
func (c *Conductor) setupOf(ctx context.Context, mirror, base string) (projectSetup, error) {
	doc, _, err := c.Git.Show(ctx, mirror, base, ".nightshift/project.yaml")
	if err != nil {
		return projectSetup{}, fmt.Errorf("conductor: %w", err)
	}
	pats, perr := policy.ProjectProtected(doc)
	con, cerr := policy.NewConstitution(pats)
	if perr != nil || cerr != nil {
		// The guard rejects every patch on such a file anyway; Lead still runs, so it can plan the fix.
		c.log().WarnContext(ctx, "project.yaml protected paths unreadable; Lead gets the built-in ones", "error", errors.Join(perr, cerr))
		if pats, perr = policy.ProjectProtected(""); perr != nil {
			return projectSetup{}, fmt.Errorf("conductor: %w", perr)
		}
		if con, cerr = policy.NewConstitution(nil); cerr != nil {
			return projectSetup{}, fmt.Errorf("conductor: %w", cerr)
		}
	}
	mise, _, err := c.Git.Show(ctx, mirror, base, "mise.toml")
	if err != nil {
		return projectSetup{}, fmt.Errorf("conductor: %w", err)
	}
	return projectSetup{protected: pats, tools: pinnedTools(mise), con: con}, nil
}

// pinnedTools lists the tool names of the `[tools]` table of a mise.toml.
func pinnedTools(doc string) []string {
	var out []string
	in := false
	for line := range strings.SplitSeq(doc, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			in = line == "[tools]"
			continue
		}
		if name, _, ok := strings.Cut(line, "="); ok && in {
			out = append(out, strings.Trim(strings.TrimSpace(name), `"'`))
		}
	}
	return out
}

// note is the part of Lead's prompt that names the protected paths and the toolchain.
func (s projectSetup) note() string {
	tools := "nothing"
	if len(s.tools) > 0 {
		tools = strings.Join(s.tools, ", ")
	}
	return "\n\nProtected paths of this project: " + strings.Join(s.protected, ", ") + ". Builder's patch may not touch them, and nightshift rejects one that does. " +
		"A task never asks Builder to change one. When the work needs such a change (a build or CI target, a toolchain pin, the project file), put the exact change in a document that the owner applies in a separate pull request, name that document in a criterion, and say in the goal that it must be merged before Builder starts. " +
		"The worker has no language toolchain of its own: it installs only what `mise.toml` pins, and this project pins " + tools + ". " +
		"A task that builds or tests code in a language not pinned there cannot run until that pin is merged; say so before the spec and ask the owner for that change first."
}

// protectedWork returns the protected paths that a spec's goal, criteria or task titles name, when
// the spec does not say that they are protected; a spec that names them as the owner's separate
// change says so.
func (s projectSetup) protectedWork(spec json.RawMessage) []string {
	if s.con == nil {
		return nil
	}
	var sp struct {
		Goal     string `json:"goal"`
		Criteria []struct {
			Given string `json:"given"`
			When  string `json:"when"`
			Then  string `json:"then"`
		} `json:"acceptance_criteria"`
		Tasks []struct {
			Title string `json:"title"`
		} `json:"tasks"`
	}
	if json.Unmarshal(spec, &sp) != nil {
		return nil
	}
	text := []string{sp.Goal}
	for _, c := range sp.Criteria {
		text = append(text, c.Given, c.When, c.Then)
	}
	for _, t := range sp.Tasks {
		text = append(text, t.Title)
	}
	words := pathWords(strings.Join(text, "\n"))
	if slices.ContainsFunc(words, func(w string) bool { return strings.EqualFold(w, "protected") }) {
		return nil
	}
	return s.con.Names(words)
}

// pathWords splits prose into words that may be paths: quotes, brackets and trailing punctuation go.
func pathWords(text string) []string {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("`\"'«»“”()[]{},;", r)
	})
	for i, w := range words {
		words[i] = strings.TrimRight(w, ".:!?")
	}
	return words
}

// setupAt reads the setup at the commit Lead worked on, or at the base branch when none is known.
func (c *Conductor) setupAt(ctx context.Context, repo, sha string) (projectSetup, error) {
	mirror, err := c.mirror(ctx, repo)
	if err != nil {
		return projectSetup{}, err
	}
	if sha == "" {
		if sha, err = c.Git.Rev(ctx, mirror, c.base()); err != nil {
			return projectSetup{}, fmt.Errorf("conductor: %w", err)
		}
	}
	return c.setupOf(ctx, mirror, sha)
}

// checkProtectedWork sends a spec that asks Builder to change a protected path back to Lead once,
// as a soft rejection; a second such spec reaches the owner with a note that names the paths. It
// shares the one soft send-back per owner message with the coverage check, so the two never add up
// to more than one extra Lead round.
func (c *Conductor) checkProtectedWork(ctx context.Context, task bookdb.BookTask, job bookdb.BookJob, spec json.RawMessage) (note string, back bool, err error) {
	var lead jobsapi.Job
	_ = json.Unmarshal(job.Payload, &lead) // a job without a base reads the current one
	setup, err := c.setupAt(ctx, task.Repo, lead.BaseSHA)
	if err != nil {
		// A help for Lead, not a gate: the constitution still rejects the patch, so a failed read
		// must not hold the spec back.
		c.log().WarnContext(ctx, "protected-path check skipped", "task", task.ID, "error", err)
		return "", false, nil
	}
	hits := setup.protectedWork(spec)
	if len(hits) == 0 {
		return "", false, nil
	}
	list := strings.Join(hits, ", ")
	events, err := bookdb.New(c.Pool).ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
	if err != nil {
		return "", false, fmt.Errorf("conductor: %w", err)
	}
	if softRejectionsAfterOwner(events) < 1 {
		return "", true, c.sendReplyBackSoft(ctx, task, job, fmt.Errorf("the spec names protected paths that Builder's patch may not touch: %s. "+
			"Keep their change out of the tasks: put the exact change in a document the owner applies in a separate pull request, name it in a criterion, and say that it is protected and needed before Builder starts. "+
			"If the spec only mentions a path, say that it stays unchanged because it is protected", list))
	}
	return "\n\nBuilder cannot change these protected paths: " + list + ". The owner changes them in a separate pull request.", false, nil
}

// SetupNote is the setup note of a Lead prompt for the project file and mise.toml of a repository,
// for a Lead eval that runs outside the conductor. A project file that does not parse gives the
// built-in paths, as in a real run.
func SetupNote(projectDoc, miseDoc string) (string, error) {
	pats, err := policy.ProjectProtected(projectDoc)
	if err != nil {
		if pats, err = policy.ProjectProtected(""); err != nil {
			return "", fmt.Errorf("setup note: %w", err)
		}
	}
	return projectSetup{protected: pats, tools: pinnedTools(miseDoc)}.note(), nil
}
