package harness

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ilyachakun/nightshift/schemas"
)

// Normalize repairs the near misses a model makes against a result schema, so a whole run is not
// lost to a detail (N17): an optional string left empty is dropped, a free-text string over its
// maxLength is cut at a word boundary, an enum value in the wrong case takes the schema's case, and
// a trimmable list over its maxItems keeps its first items. Strings with a pattern or a format and
// anything else are left alone. ok is false
// when nothing changed. The caller validates the result again; a repair never replaces that check.
func Normalize(schema, output []byte) (fixed []byte, ok bool) {
	flat, err := schemas.Standalone(schema)
	if err != nil {
		return nil, false
	}
	var sc, doc any
	if json.Unmarshal(flat, &sc) != nil || json.Unmarshal(output, &doc) != nil {
		return nil, false
	}
	if !repair(doc, sc, false) {
		return nil, false
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, false
	}
	return out, true
}

// trimmable are the arrays a run may lose the tail of: a model's own notes, memory proposals and
// the items of an evidence line or a handoff list. Options, findings, criteria and scenarios are
// never cut, since the order or the whole set carries the meaning.
var trimmable = map[string]bool{"notes": true, "memory": true, "checked": true, "inferred": true, "list": true}

// cuttable are the free-text fields that are only shown to a person, so a cut end loses detail, not
// meaning. A spec, a document body, a chat text and a quote are never cut: a cut one would ship or
// stop matching its source. Every string inside cutInside may be cut too.
var (
	cuttable  = map[string]bool{"summary": true, "understood": true, "draft": true, "consequence": true, "rationale": true}
	cutInside = map[string]bool{"notes": true, "checked": true, "inferred": true, "list": true}
)

// repair walks a decoded value beside its schema and fixes it in place; it reports a change. cut
// says whether free text below this node may be cut.
func repair(node, schema any, cut bool) bool {
	sc, _ := schema.(map[string]any)
	switch v := node.(type) {
	case []any:
		changed := false
		for i, item := range v {
			if s, ok := fixString(item, sc["items"], cut); ok {
				v[i], changed = s, true
				continue
			}
			changed = repair(item, sc["items"], cut) || changed
		}
		return changed
	case map[string]any:
		props, _ := sc["properties"].(map[string]any)
		required, _ := sc["required"].([]any)
		changed := false
		for k := range v {
			if p, declared := props[k]; declared {
				changed = repairField(v, k, p, slices.Contains(required, any(k)), cut) || changed
			}
		}
		return changed
	}
	return false
}

// repairField fixes the member k of an object against its property schema p.
func repairField(obj map[string]any, k string, p any, required, cut bool) bool {
	item := obj[k]
	if s, isString := item.(string); isString && strings.TrimSpace(s) == "" && !required && minLength(p) > 0 {
		delete(obj, k)
		return true
	}
	if s, ok := fixString(item, p, cut || cuttable[k]); ok {
		obj[k] = s
		return true
	}
	changed := false
	if list, ok := item.([]any); ok && trimmable[k] {
		if n, ok := p.(map[string]any)["maxItems"].(float64); ok && len(list) > int(n) {
			item, changed = list[:int(n)], true
			obj[k] = item
		}
	}
	return repair(item, p, cut || cutInside[k]) || changed
}

// fixString puts an enum value in the schema's case or, when cut allows it, cuts a free-text string
// to its maxLength.
func fixString(value, schema any, cut bool) (string, bool) {
	s, isString := value.(string)
	sc, _ := schema.(map[string]any)
	if !isString || sc == nil {
		return "", false
	}
	if enum, ok := sc["enum"].([]any); ok {
		for _, e := range enum {
			if es, ok := e.(string); ok && es != s && strings.EqualFold(es, strings.TrimSpace(s)) {
				return es, true
			}
		}
		return "", false
	}
	limit, ok := sc["maxLength"].(float64)
	_, pattern := sc["pattern"]
	_, format := sc["format"]
	if !cut || !ok || pattern || format || utf8.RuneCountInString(s) <= int(limit) {
		return "", false
	}
	return cutText(s, int(limit)), true
}

func minLength(schema any) float64 {
	sc, _ := schema.(map[string]any)
	n, _ := sc["minLength"].(float64)
	return n
}

// cutText keeps at most limit runes of s, ending at a word boundary when one is near, with "…".
func cutText(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	keep := string(r[:max(0, limit-1)])
	if i := strings.LastIndexAny(keep, " \n\t"); i > len(keep)/2 {
		keep = keep[:i]
	}
	return strings.TrimRight(keep, " \n\t,;:.-–—") + "…"
}
