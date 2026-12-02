package dispatch

import (
	"encoding/json"
	"testing"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// TestQuoteToleratesMarksAndEllipsis: a quote that differs from the owner's message only in quote
// marks, dashes, case, trailing dots, chat formatting or an ellipsis is the owner's words; a quote
// with a changed or added word is not (N17).
func TestQuoteToleratesMarksAndEllipsis(t *testing.T) {
	owner := []bookdb.BookEvent{leadEv("owner_message", "Keep latency > 200ms and keep 5 degrees. Do not delete the cache, not even the cache today."), leadEv("task_created", "Бюджет LLM и эталонные вопросы *не решай сам*, просто оставь их в списке «что нужно до старта» как вопросы ко мне. MVP = фазы 1–3 (портфель, график, чат).")}
	for quote, ok := range map[string]bool{
		"Бюджет LLM и эталонные вопросы не решай сам":                    true,
		"оставь их в списке \"что нужно до старта\" как вопросы ко мне.": true,
		"MVP = фазы 1-3 (портфель, график, чат)":                         true,
		"Бюджет LLM ... как вопросы ко мне":                              false, // the ellipsis skips "не решай сам"
		"просто оставь их ... как вопросы ко мне":                        true,
		"бюджет llm и эталонные вопросы… не решай сам":                   true,
		"Бюджет LLM и эталонные вопросы реши сам":                        false,
		"как вопросы ко мне … Бюджет LLM":                                false,
		"MVP = фазы 1–4": false,
	} {
		spec, _ := json.Marshal(map[string]any{"acceptance_criteria": []map[string]string{{"id": "AC-1", "source_quote": quote}}})
		if err := checkQuotes(owner, spec); (err == nil) != ok {
			t.Errorf("%q: got %v, want accepted=%t", quote, err, ok)
		}
	}
}
