package dispatch

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// notInBrowser matches scenario text that only a check outside the browser can settle: the
// repository against main, file bytes, CI runs, test commands, process output. The Verifier's
// acceptance job has only the browser (ADR 0029), so such a scenario can only escalate the task
// (V4 on the Mac, 2026-11-28: raw bytes, a file against main, CI passing). It matches phrases,
// not single words, so a page named "Pipeline" or a "Commit" button is still a browser scenario.
// The job opens only the preview, so production and the state after a release or a rollback are
// out too (V4 on the Mac, task #1015: "on the production page after the rollback"). Running a
// script or a command is out as well: a script task's preview shows at most its files (journey
// spec-edit on the Mac, 2026-12-02).
var notInBrowser = regexp.MustCompile(`(?i)\b(git (diff|log|show|status)|(against|vs\.?|versus|compared (to|with)) (the )?main\b|main branch|raw bytes|byte order mark|\bbom\b|hexdump|line endings|crlf|ci (passes|is green|run|job|checks?)|github actions|go test|npm test|make (test|verify)|exit code|stdout|stderr|in the shell|server logs?|log files?|` +
	`production (page|site|url|server|environment|instance|revision|deploy(ment)?)|live site|(on|in|to) (the )?production\s*([.,;\n]|$)|(released|rolled back|deployed) to production|` +
	`post-(release|rollback|deploy(ment)?)|(after|once|when) (the )?(release|rollback|roll-?back|deploy(ment)?) (is |was |has (been )?)?(finished|done|completed?|over|ended)\b|after the roll-?back\b)|` +
	`продакшен|продакшн|(^|\s)(в|на) проде|после (релиза|отката|выкатки|деплоя)|откат (завершён|завершен|закончен)|` +
	`\b(owner|user|visitor|person|developer|operator|you|they|someone) (runs|ran|re-?runs|executes|executed)\b[^.\n]{0,40}?[\w-]+\.(sh|py|rb|pl|ps1)\b|(^|[.;:]\s*)(run|execute)\s+\S*\.(sh|py|rb|pl|ps1)\b|` +
	`\b(owner|user|visitor|person|developer|operator|you|they|someone) (runs|ran|executes|executed) (the |this |a |that |those |both )?([\w-]+ )?(scripts?|cli( tool)?)\b|\bscripts? (is|are|was|were|gets|get) (run|executed|called|invoked)\b|` +
	"(^|[\\s`])\\./[\\w./-]+\\.(sh|py|rb|pl|ps1)\\b|" + `\b(bash|sh|zsh|python3?|node) [\w./-]+\.(sh|py|js|ts)\b|\b(the script|the command|the cli|the tool) (prints|outputs)\b|` +
	`\b(in|from|into) (a|the) (terminal|shell)\b([^ \w]|$| (window|session|prompt|is|are|shows?|prints?|reads|says|has|contains|lists))|\b(on|from) the command line\b|(запуск|запуст)\S* (скрипт|команд)|(запуска|выполня)\S*\s+(\S+\s+)?\S*\.(sh|py)\b|скрипт выводит|в терминале`)

// scenario is one hidden scenario as Lead writes it (schemas/lead-reply.json).
type scenario struct {
	ID    string `json:"id"`
	Given string `json:"given"`
	When  string `json:"when"`
	Then  string `json:"then"`
}

// splitObservable parses the hidden scenarios of a Lead reply and splits them into the ones a
// browser can check and the ids of the others.
func splitObservable(result json.RawMessage) (keep []scenario, out []string) {
	var r struct {
		Scenarios []scenario `json:"hidden_scenarios"`
	}
	if json.Unmarshal(result, &r) != nil {
		return nil, nil
	}
	for _, s := range r.Scenarios {
		if notInBrowser.MatchString(s.Given + "\n" + s.When + "\n" + s.Then) {
			out = append(out, s.ID)
			continue
		}
		keep = append(keep, s)
	}
	return keep, out
}

// eventHiddenSentBack is the one send-back of a spec for scenarios a browser cannot check. It
// is its own kind, so it never takes Lead's one correction for other rules (lead.rejected).
const eventHiddenSentBack = "hidden.sent_back"

// errNotInBrowser is the note Lead gets for scenarios a browser cannot check.
func errNotInBrowser(ids []string) error {
	return fmt.Errorf("hidden scenarios %s cannot be checked in a browser on the preview: the acceptance job has no shell, Git or file access. "+
		"Keep hidden scenarios to what a person sees and does on the preview; move what these check (a diff, file bytes, CI, tests, logs, running a script or a command, production or the state after a release or rollback) "+
		"into the acceptance criteria, where review and the checks cover it, and send the spec again. A change with nothing a person sees on the preview (a script, a command-line tool, a config file, a document) gets `hidden_scenarios: []`", strings.Join(ids, ", "))
}
