package search

import (
	"context"
	"fmt"
	"slices"
)

// Reader is who asks the index. What a reader may see is fixed here, in code, never by the
// caller, the prompt or the client (docs/plan/knowledge/README.md, "One reader").
type Reader string

// The readers of the index.
const (
	// ReaderLead is Lead's prompt: it may read the hidden scenarios' visibility.
	ReaderLead Reader = "lead"
	// ReaderBuilder is Builder's prompt: never the documents only Lead and the Verifier see.
	ReaderBuilder Reader = "builder"
	// ReaderVerifier is the Verifier's prompt.
	ReaderVerifier Reader = "verifier"
	// ReaderChat is `/ns search` in the tenant's chat, which more people than the owner may read.
	ReaderChat Reader = "chat"
	// ReaderOperator is `nightshift search` on the host, run by whoever runs the instance.
	ReaderOperator Reader = "operator"
	// ReaderDoor is the MCP door: a client outside the host, holding one tenant's token.
	ReaderDoor Reader = "door"
)

// doorKinds are the document kinds the MCP door may ask for; an empty list means all of them.
var doorKinds = []string{"task", "task_outcome", "note", "learning"}

// kindsOf narrows a reader to these kinds whatever the caller asks; a reader not listed reads
// every kind its visibility allows.
var kindsOf = map[Reader][]string{ReaderDoor: doorKinds}

// visible lists the visibility levels each reader may read.
var visible = map[Reader][]string{
	ReaderLead:     {"all", "lead_verifier"},
	ReaderBuilder:  {"all"},
	ReaderVerifier: {"all", "lead_verifier"},
	ReaderChat:     {"all"},
	ReaderOperator: {"all", "lead_verifier"},
	ReaderDoor:     {"all"},
}

// prompt readers feed an agent's prompt, which takes no unverified note (design section 13).
var prompt = map[Reader]bool{ReaderLead: true, ReaderBuilder: true, ReaderVerifier: true}

// Read searches the tenant's documents and the factory's lessons as the reader: the visibility comes from the reader, the
// tenant from the caller's job, door or command, never from words of the query.
func (ix *Index) Read(ctx context.Context, r Reader, tenant, text string, kinds []string, limit int) ([]Hit, error) {
	v, ok := visible[r]
	if !ok {
		return nil, fmt.Errorf("search: unknown reader %q", r)
	}
	if tenant == "" {
		return nil, fmt.Errorf("search: reader %s names no tenant", r)
	}
	if only, ok := kindsOf[r]; ok {
		for _, k := range kinds {
			if !slices.Contains(only, k) {
				return nil, fmt.Errorf("search: reader %s may not read kind %q; it reads %v", r, k, only)
			}
		}
		if len(kinds) == 0 {
			kinds = only
		}
	}
	if tenant == FactoryScope {
		return nil, fmt.Errorf("search: reader %s names the factory scope as its tenant", r)
	}
	// Every reader also reads the factory's lessons; tenant text never crosses tenants.
	return ix.Search(ctx, Query{Tenant: tenant, Factory: true, Text: text, Kinds: kinds, Visible: v, ActiveOnly: prompt[r], Limit: limit})
}
