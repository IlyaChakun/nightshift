package dispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// pathExt are the extensions that make a word of a basis a repository path. A directory ends with
// a slash. Anything else is free text ("roadmap README 1.2", "PR 16", "the book search") and is
// never checked: the check catches a path Lead named that is not there, not a vague source.
var pathExt = regexp.MustCompile(`(?i)\.(md|go|ya?ml|json|toml|sql|tsx?|jsx?|py|sh|txt|html|css|mod|sum|lock)$`)

// bareExt are the extensions a file name without a directory may have: ".js" or ".ts" alone is
// usually a product ("Node.js"), not a file.
var bareExt = regexp.MustCompile(`(?i)\.(md|go|ya?ml|json|toml|sql|mod|sum|lock|txt)$`)

// gitName is what the git reader accepts as a path; any other name is not checked.
var gitName = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]*$`)

// sectionWord begins the rest of an entry that names a place in a file ("docs/design.md section 7").
var sectionWord = regexp.MustCompile(`(?i)^(section|§|line|lines|chapter|heading|\()`)

// repoPath returns the repository path an entry of a basis names, or false when the entry is
// free text, a URL or not a clean relative path (N22).
func repoPath(entry string) (string, bool) {
	entry = strings.TrimSpace(entry)
	if entry == "" || strings.Contains(entry, "://") {
		return "", false
	}
	token, rest, _ := strings.Cut(entry, " ")
	if rest = strings.TrimSpace(rest); rest != "" && !sectionWord.MatchString(rest) {
		return "", false
	}
	token = strings.TrimRight(token, ",;.")
	token, _, _ = strings.Cut(token, "#")
	if i := strings.LastIndex(token, ":"); i > 0 && strings.Trim(token[i+1:], "0123456789-") == "" && len(token) > i+1 {
		token = token[:i] // file.go:12 or file.go:12-20
	}
	dir := strings.HasSuffix(token, "/")
	clean := path.Clean(token)
	if clean == "." || clean != strings.TrimSuffix(token, "/") || strings.HasPrefix(clean, "/") || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	if !gitName.MatchString(clean) {
		return "", false
	}
	if !dir && (!pathExt.MatchString(clean) || !strings.Contains(clean, "/") && !bareExt.MatchString(clean)) {
		return "", false
	}
	return clean, true
}

// namedPaths lists, once each and in order, the repository paths a Lead reply names as checked
// (`basis.checked`) or as the spec's records (`adr_paths`). `prd_path` is not one: it names where
// the PRD would live, and the role says the file need not exist (roles/lead.md).
func namedPaths(raw json.RawMessage) []string {
	var r struct {
		Basis *struct {
			Checked []string `json:"checked"`
		} `json:"basis"`
		Spec *struct {
			ADRPaths []string `json:"adr_paths"`
		} `json:"spec"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return nil
	}
	var entries []string
	if r.Basis != nil {
		entries = append(entries, r.Basis.Checked...)
	}
	if r.Spec != nil {
		entries = append(entries, r.Spec.ADRPaths...)
	}
	var out []string
	for _, e := range entries {
		if p, ok := repoPath(e); ok && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// ownDocuments are the paths of the files the reply itself returns.
func ownDocuments(raw json.RawMessage) []string {
	var r struct {
		Docs []struct {
			Path string `json:"path"`
		} `json:"documents"`
	}
	var out []string
	if json.Unmarshal(raw, &r) == nil {
		for _, d := range r.Docs {
			out = append(out, d.Path)
		}
	}
	return out
}

// basisPathsStep checks that each repository path a Lead reply names exists at the base commit or is
// one of the reply's own documents. The first miss since the owner's last message sends the reply
// back with the paths named; a second one lets it through, and note is the line the owner reads
// under the reply. back means the reply went back to Lead.
func (c *Conductor) basisPathsStep(ctx context.Context, task bookdb.BookTask, job bookdb.BookJob) (note string, back bool, err error) {
	if c.Git == nil {
		return "", false, nil
	}
	named := namedPaths(job.Result)
	if len(named) == 0 {
		// The line is written for a reply that names no path too, so a missing line means the check
		// did not run (N22 live check, 2026-12-03: a reply without paths left no line at all).
		c.log().InfoContext(ctx, "basis paths checked", "task", task.ID, "named", 0, "missing", 0, "paths", "")
		return "", false, nil
	}
	mirror, err := c.mirror(ctx, task.Repo)
	if err != nil {
		return "", false, err
	}
	base, err := c.Git.Rev(ctx, mirror, c.base())
	if err != nil {
		return "", false, fmt.Errorf("conductor: %w", err)
	}
	own := ownDocuments(job.Result)
	var missing []string
	for _, p := range named {
		if slices.Contains(own, p) {
			continue
		}
		kind, err := c.Git.ObjectKind(ctx, mirror, base, p)
		if err != nil {
			// A name the reader refuses is not a missing file: the check never fails a reply.
			c.log().WarnContext(ctx, "basis path not checked", "task", task.ID, "path", p, "error", err)
			continue
		}
		if kind == "" {
			missing = append(missing, p)
		}
	}
	var events []bookdb.BookEvent
	if len(missing) > 0 {
		if events, err = bookdb.New(c.Pool).ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true}); err != nil {
			return "", false, fmt.Errorf("conductor: %w", err)
		}
		planned := plannedPaths(job.Result, events)
		missing = slices.DeleteFunc(missing, func(p string) bool { return slices.Contains(planned, p) })
	}
	list := strings.Join(missing, ", ")
	// A line per run: a check that finds nothing prints nothing else, and a missing line would mean it never ran.
	c.log().InfoContext(ctx, "basis paths checked", "task", task.ID, "named", len(named), "missing", len(missing), "paths", list)
	if len(missing) == 0 {
		return "", false, nil
	}
	if pathRejectionsAfterOwner(events, job.ID) < 1 {
		return "", true, c.sendBackSoft(ctx, task, job, fmt.Errorf("these paths are not in the repository at its base commit: %s. Name in `basis.checked` only files you opened, say in `inferred` or in the text what you could not open, and list in `adr_paths` only records that exist or that you return in `documents`: an ADR the spec needs is yours to write now, never a task for Builder", list), true)
	}
	return "\n\nNot found in the repository: " + list + ".", false, nil
}

// plannedPaths are the files the task plans to add, which need not exist yet: the `prd_path` of the
// reply's spec and of the task's latest earlier spec, not of every spec it ever had. A Lead that names its planned PRD among the files
// it checked is not citing a file that is not there (journey owner-question, 2026-12-02: every Lead
// turn went back once for the PRD path the spec itself planned).
func plannedPaths(raw json.RawMessage, events []bookdb.BookEvent) []string {
	var out []string
	add := func(spec json.RawMessage) {
		var s struct {
			PRDPath string `json:"prd_path"`
		}
		if json.Unmarshal(spec, &s) != nil {
			return
		}
		if p, ok := repoPath(s.PRDPath); ok && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	var r struct {
		Spec json.RawMessage `json:"spec"`
	}
	if json.Unmarshal(raw, &r) == nil && r.Spec != nil {
		add(r.Spec)
	}
	if spec := earlierSpec(events); spec != nil {
		add(spec)
	}
	return out
}

// pathRejectionsAfterOwner counts the basis-path send-backs since the owner's last message,
// leaving out the current job's own event so that a repeated consumption does not count it.
func pathRejectionsAfterOwner(events []bookdb.BookEvent, jobID int64) int {
	n := 0
	for _, e := range slices.Backward(events) {
		switch {
		case e.Kind == "task_created" || e.Kind == "owner_message" || e.Kind == eventResearchRequested:
			return n
		case e.Kind == eventLeadRejected && isPathRejection(e) && !ofJob(e, jobID):
			n++
		}
	}
	return n
}

// isPathRejection reports whether a rejection event came from the basis-path check.
func isPathRejection(e bookdb.BookEvent) bool {
	var p struct {
		Paths bool `json:"paths"`
	}
	return json.Unmarshal(e.Payload, &p) == nil && p.Paths
}

// MissingPaths lists the repository paths a Lead reply names that exist neither by exists nor among
// the reply's own documents. A frozen Lead case grades with it (`basis_paths`), on the files of the
// fixture repository.
func MissingPaths(raw json.RawMessage, exists func(string) bool) []string {
	own := ownDocuments(raw)
	var out []string
	for _, p := range namedPaths(raw) {
		if !slices.Contains(own, p) && !exists(p) {
			out = append(out, p)
		}
	}
	return out
}
