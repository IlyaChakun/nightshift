package search

import (
	"context"
	"fmt"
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
)

// visible lists the visibility levels each reader may read.
var visible = map[Reader][]string{
	ReaderLead:     {"all", "lead_verifier"},
	ReaderBuilder:  {"all"},
	ReaderVerifier: {"all", "lead_verifier"},
	ReaderChat:     {"all"},
	ReaderOperator: {"all", "lead_verifier"},
}

// Read searches the tenant's documents as the reader: the visibility comes from the reader, the
// tenant from the caller's job, door or command, never from words of the query.
func (ix *Index) Read(ctx context.Context, r Reader, tenant, text string, kinds []string, limit int) ([]Hit, error) {
	v, ok := visible[r]
	if !ok {
		return nil, fmt.Errorf("search: unknown reader %q", r)
	}
	if tenant == "" {
		return nil, fmt.Errorf("search: reader %s names no tenant", r)
	}
	return ix.Search(ctx, Query{Tenant: tenant, Text: text, Kinds: kinds, Visible: v, Limit: limit})
}
