package onboard

import (
	"fmt"
	"io/fs"
	"strings"
)

// HowWeWork is the owner's answers to the "how we work" interview of the onboard-tenant skill:
// what the project is for, quality bars, documents, language, how far Lead clarifies, what may
// merge without the owner. It lives in the project's repository, so a new or moved instance
// loses nothing; project.yaml lists it in `instructions`, so every role reads it (design section 17).
const HowWeWork = "docs/how-we-work.md"

// draftHowWeWork is the interview's draft in tenants/<name>/onboarding/.
const draftHowWeWork = "how-we-work.md"

// howWeWorkSections are the headings the file must have, one per interview topic, so a role
// finds an answer by its heading and a skipped topic is caught before the pull request.
var howWeWorkSections = []string{
	"## What we build",
	"## Code quality",
	"## Tests",
	"## Documents and notes",
	"## Language",
	"## Clarifying a task",
	"## Merging",
}

// unanswered marks a question of templates/how-we-work.md that has no answer yet.
const unanswered = "(ask)"

// checkHowWeWork lists the headings the draft lacks and the questions it leaves unanswered.
func checkHowWeWork(text []byte) []Problem {
	lines := strings.Split(string(text), "\n")
	var out []Problem
	for i, l := range lines {
		if strings.Contains(l, unanswered) {
			out = append(out, Problem{File: draftHowWeWork, Message: fmt.Sprintf("line %d is not answered yet: %s", i+1, strings.TrimSpace(l))})
		}
	}
	for _, h := range howWeWorkSections {
		found := false
		for _, l := range lines {
			if strings.TrimSpace(l) == h {
				found = true
				break
			}
		}
		if !found {
			out = append(out, Problem{File: draftHowWeWork, Message: fmt.Sprintf("no %q section: the onboard-tenant skill asks about it", h)})
		}
	}
	return out
}

// addHowWeWork puts the interview's answers into the pull request's files when the repository
// has none yet, or returns why it cannot. listed reports whether project.yaml names the file in
// `instructions`: the runner reads only listed files, so an unlisted one would reach no role.
func addHowWeWork(repo, drafts fs.FS, files map[string][]byte, listed bool) []Problem {
	var out []Problem
	text, err := fs.ReadFile(drafts, draftHowWeWork)
	switch {
	case exists(repo, HowWeWork):
		if err == nil {
			out = append(out, Problem{File: draftHowWeWork, Warning: true, Message: "the repository already has " + HowWeWork + "; it is kept and this draft is not used"})
		}
	case err != nil && exists(repo, ".nightshift/project.yaml"):
		// onboarded before the interview had this part: tenant doctor warns until the file exists
		return []Problem{{File: draftHowWeWork, Warning: true, Message: "no draft and no " + HowWeWork + " in the repository: run the onboard-tenant skill's \"how we work\" interview"}}
	case err != nil:
		return []Problem{{File: draftHowWeWork, Message: "the draft is missing: the onboard-tenant skill writes it from the \"how we work\" interview"}}
	default:
		if missing := checkHowWeWork(text); len(missing) > 0 {
			return missing
		}
		files[HowWeWork] = text
	}
	if !listed {
		out = append(out, Problem{File: draftProject, Message: "list " + HowWeWork + " in `instructions`, with AGENTS.md or the project's own instruction files, or no role reads it"})
	}
	return out
}
