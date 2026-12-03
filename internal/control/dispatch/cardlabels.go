package dispatch

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ilyachakun/nightshift/internal/control/chatapi"
	"github.com/ilyachakun/nightshift/internal/control/leadreply"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// cardLabels are the fixed words the factory adds around Lead's text on a card. Lead writes the
// body in the chat language (`languageNote`); these labels are code, so they follow the same
// language: Russian when the chat is Russian, English otherwise (the only other set).
type cardLabels struct {
	Understood, Checked, Inferred, Confidence  string
	NotInScope, Tasks, DuplicateOf, Thread     string
	Recommended, LeadAddition, Draft, Criteria string
	MergeOwner, MergeFactory, FromPlan         string
	AutoStart, SpecUnchanged                   string
	NotBefore, Priority                        string
	Level                                      map[string]string // confidence values
}

func labelsFor(ru bool) cardLabels {
	if ru {
		return cardLabels{
			Understood: "Я понял так", Checked: "Проверено", Inferred: "Предположено", Confidence: "Уверенность",
			NotInScope: "Вне задачи", Tasks: "Задачи", DuplicateOf: "Дубликат задачи", Thread: "тред",
			NotBefore: "не раньше", Priority: "приоритет", Recommended: "рекомендую", LeadAddition: "дополнение Lead", Draft: "Черновик", Criteria: "Критерии приёмки", MergeOwner: "Мерж: PR ждёт тебя", MergeFactory: "Мерж: фабрика сама, по правилам проекта", FromPlan: "Из карточки плана", AutoStart: "Стартует без Approve: карточку плана ты уже утвердил (review.planned_autostart)",
			SpecUnchanged: "Lead не прислал новую спеку: это прежняя, без изменений. Approve, Edit или Reject, как раньше.",
			Level:         map[string]string{"high": "высокая", "medium": "средняя", "low": "низкая"},
		}
	}
	en := leadreply.English()
	return cardLabels{
		Understood: "I understood", Checked: en.Checked, Inferred: en.Inferred, Confidence: en.Confidence,
		NotInScope: "Not in scope", Tasks: "Tasks", DuplicateOf: "Duplicate of task", Thread: "thread",
		NotBefore: "not before", Priority: "priority", Recommended: "recommended", LeadAddition: "Lead's addition", Draft: "Draft so far", Criteria: "Acceptance criteria", MergeOwner: "Merge: the pull request waits for you", MergeFactory: "Merge: the factory, under the project's rules", FromPlan: "From plan card", AutoStart: "Starts without Approve: you approved the plan card when it merged (review.planned_autostart)",
		SpecUnchanged: "Lead sent no new spec: this is the earlier one, unchanged. Approve, Edit or Reject as before.",
	}
}

// labelsOf picks the labels for a task's cards from the chat language (russian).
func (c *Conductor) labelsOf(ctx context.Context, task bookdb.BookTask) cardLabels {
	return labelsFor(c.russian(ctx, task))
}

// russian reports whether a task's cards are in Russian: from the tenant's chat language, or,
// for `auto`, from the owner's last message.
func (c *Conductor) russian(ctx context.Context, task bookdb.BookTask) bool {
	if c.ChatLanguage != "" && c.ChatLanguage != "auto" {
		return chatapi.WantsRussian(c.ChatLanguage, "")
	}
	events, err := bookdb.New(c.Pool).ListTaskEvents(ctx, pgtype.Int8{Int64: task.ID, Valid: true})
	if err != nil {
		return false
	}
	texts := ownerTexts(events)
	return len(texts) > 0 && chatapi.IsRussian(texts[len(texts)-1])
}
