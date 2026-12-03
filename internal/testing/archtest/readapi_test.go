package archtest_test

import (
	"slices"
	"strings"
	"testing"
)

// readapiDenied are the packages the read API may not reach, directly or through another package:
// the ones that decide, send, merge, push or deploy (ADR 0035, "Read only, in four layers").
var readapiDenied = []string{
	"internal/control/doors", "internal/control/outbox", "internal/control/codehost", "internal/control/trustedgit",
	"internal/control/train", "internal/control/deploy", "internal/control/dispatch", "internal/control/settings",
	"internal/control/jobserver", "internal/adapters",
}

// TestReadAPIReachesNoWritePackage walks the import graph from the read API; a path to a package
// that can decide, send or push fails the test, so a handler cannot gain a write path unseen.
func TestReadAPIReachesNoWritePackage(t *testing.T) {
	t.Parallel()
	const root = "internal/experience/readapi"
	graph := map[string][]string{}
	for _, p := range listModule(t) {
		graph[p.Path] = p.Imports
	}
	if _, ok := graph[root]; !ok {
		t.Fatalf("%s is not in the module graph", root)
	}
	prev := map[string]string{}
	queue := []string{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, imp := range graph[n] {
			if _, seen := prev[imp]; seen || imp == root || !strings.HasPrefix(imp, "internal/") {
				continue
			}
			prev[imp] = n
			if slices.ContainsFunc(readapiDenied, func(d string) bool { return imp == d || strings.HasPrefix(imp, d+"/") }) {
				t.Errorf("the read API reaches %s: %s", imp, strings.Join(append(pathTo(prev, n), imp), " → "))
				continue
			}
			queue = append(queue, imp)
		}
	}
}
