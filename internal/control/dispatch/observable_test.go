package dispatch

import (
	"encoding/json"
	"testing"
)

// The check matches what only a check outside the browser settles, and leaves page words alone
// (review of the V4 fix: a "Pipeline" page or a "Commit" button is a browser scenario).
func TestNotInBrowser(t *testing.T) {
	for text, want := range map[string]bool{
		"the raw bytes of hello.txt start without a BOM":      true,
		"hello.txt compared against main differs in one line": true,
		"the CI passes on the branch":                         true,
		"git diff shows one file":                             true,
		"the visitor opens the Sales pipeline page":           false,
		"the owner presses Commit changes":                    false,
		"the Repository settings tab lists two members":       false,
		"the diff view shows the change in green":             false,
		"the page shows Hello, Ann":                           false,
		// V4 on the Mac, task #1015: acceptance opens only the preview.
		"on the production page after the rollback finished the list lacks broken-release": true,
		"once the release is done the banner is gone":                                      true,
		"post-rollback the list is short":                                                  true,
		"the fix is deployed to production":                                                true,
		"the visitor checks it on production.":                                             true,
		"на странице продакшена список пуст":                                               true,
		"в проде список пуст":                                                              true,
		"the visitor is on production\nopens /\nsees X":                                    true,
		"after the rollback the list lacks broken-release":                                 true,
		"once the deploy is complete the page shows v2":                                    true,
		"после деплоя список пуст":                                                         true,
		// Review of that fix: preview words stay browser scenarios.
		"the visitor presses the Rollback button on the preview": false,
		"when the rollback dialog opens it shows v1":             false,
		"the Releases page lists v2":                             false,
		"the row shows v2 was released":                          false,
		"given the preview is deployed":                          false,
		"when the release is selected the page shows its notes":  false,
		"after the release date passes the badge shows Old":      false,
		"a visitor opens the list of production orders":          false,
		"the page shows items in production status":              false,
		"the Production schedule page shows two rows":            false,
		// Journey spec-edit on the Mac, 2026-12-02: a script task has nothing to run in a browser.
		"the owner runs the script with no arguments":    true,
		"when ./scripts/journeys/today-x.sh runs":        true,
		"bash scripts/today.sh prints 2026-12-02":        true,
		"the output in the terminal is one line":         true,
		"запустить скрипт без аргументов":                true,
		"the visitor presses Run report on the page":     false,
		"the page lists the script files of the project": false,
		"when the command palette opens it shows Search": false,
		// Review of that fix: the shapes Lead writes for a script task, and page words that stay.
		"the owner runs scripts/journeys/today.sh":              true,
		"when the owner runs `today.sh`":                        true,
		"the owner runs the scripts":                            true,
		"the script is run with no arguments":                   true,
		"the owner executes today.sh":                           true,
		"the script prints 2026-12-02":                          true,
		"the link ../settings opens the Settings page":          false,
		"the visitor clicks Run command in the command palette": false,
		"the user runs a command from the command palette":      false,
		"the output in the terminal panel shows 3 lines":        false,
		"the page shows 3 runs":                                 false,
		"the page shows http://localhost:3000/a/b":              false,
		// Second review: page words with a relative link, a Run button, a file name or "prints".
		"the link (./about) opens About":                        false,
		"the image href='./img.png' loads":                      false,
		"the visitor presses Run script on the page":            false,
		"the visitor clicks Print and it prints the invoice":    false,
		"the Runs page lists build.sh with status Failed":       false,
		"the user opens the run of deploy.sh and sees Failed":   false,
		"the visitor calls support and the page lists setup.py": false,
		"Владелец запускает today.sh":                           true,
		"the owner runs the today script":                       true,
		"run ./scripts/today.sh with no arguments":              true,
	} {
		if got := notInBrowser.MatchString(text); got != want {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
}

func TestSplitObservable(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"hidden_scenarios": []scenario{
		{ID: "HS-1", Given: "the preview", When: "a visitor opens /", Then: "the page shows Hello"},
		{ID: "HS-2", Given: "the change", When: "the file is compared with main", Then: "one line differs"},
	}})
	keep, out := splitObservable(raw)
	if len(keep) != 1 || keep[0].ID != "HS-1" || len(out) != 1 || out[0] != "HS-2" {
		t.Fatalf("keep %+v, out %v", keep, out)
	}
}

func TestUniqueIDsSortByNumber(t *testing.T) {
	if got := uniqueIDs([]string{"HS-10", "HS-2", "HS-2"}); len(got) != 2 || got[0] != "HS-2" || got[1] != "HS-10" {
		t.Fatalf("got %v", got)
	}
}
