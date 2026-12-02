package schemas_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/ilyachakun/nightshift/schemas"
)

// The claude CLI refused builder-result.json on the first real run: it knows neither the
// 2020-12 meta-schema nor sibling files.
func TestStandaloneResultSchemas(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"builder-result.json", "verdict.json"} {
		raw, err := schemas.FS().ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		out, err := schemas.Standalone(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, bad := range []string{`"$schema"`, `"$id"`, `.json"`} {
			if strings.Contains(string(out), bad) {
				t.Errorf("%s still holds %s", name, bad)
			}
		}
		if !strings.Contains(string(out), `"gotcha"`) {
			t.Errorf("%s lost the note schema", name)
		}
	}
}

func TestStandaloneRejectsUnknownReference(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{`{"$ref":"missing.json"}`, `not json`} {
		if _, err := schemas.Standalone([]byte(raw)); err == nil {
			t.Errorf("%s: want an error", raw)
		}
	}
}

// Every schema a role answers with must compile on its own: the first live Lead run failed on a
// reference a sibling file kept to its own definitions.
func TestEveryResultSchemaCompilesStandalone(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"builder-result.json", "verdict.json", "lead-reply.json", "rubric-result.json", "eval-result.json"} {
		raw, err := schemas.FS().ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		out, err := schemas.Standalone(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(out))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		c := jsonschema.NewCompiler()
		if err := c.AddResource("file:///standalone.json", doc); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := c.Compile("file:///standalone.json"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Regression (market-brain, 2026-12-02): with four documents per reply, Lead regrouped a spec's
// six ADRs into four and renumbered them. A reply holds a PRD and seven ADRs.
func TestALeadReplyHoldsAPRDAndSevenADRs(t *testing.T) {
	t.Parallel()
	raw, err := schemas.FS().ReadFile("lead-reply.json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Properties struct {
			Documents struct {
				MaxItems int `json:"maxItems"`
			} `json:"documents"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if got := s.Properties.Documents.MaxItems; got < 8 {
		t.Fatalf("documents.maxItems is %d, want at least 8", got)
	}
}
