package readapi

import (
	"net/url"
	"strconv"
	"time"
)

// pageSize is how many events one page of the activity log holds.
const pageSize = 50

// groups are the kind groups the activity log filters by: the event kinds each one shows, as SQL
// LIKE patterns. A kind in no group shows only when no group is chosen.
func groups() map[string][]string {
	return map[string][]string{
		"tasks":  {"task.%", "task_created", "pr.%", "merge.%", "decision%"},
		"lead":   {"lead.%", "owner_message", "turn.%"},
		"jobs":   {"job.%", "worker.%", "builder.%", "review.%", "handoff", "patch.%", "research.%"},
		"memory": {"memory.%", "note"},
	}
}

// ActivityQuery is a page request: Before is the last id of the previous page, 0 for the first.
type ActivityQuery struct {
	Before int64
	Task   int64
	Group  string
}

// ActivityPage is one page of events, newest first. Last is the id after which the next page
// continues; it is not sent, the Next link carries it.
type ActivityPage struct {
	Events []ActivityEvent `json:"events"`
	Next   string          `json:"next,omitempty"`
	Last   int64           `json:"-"`
	More   bool            `json:"-"` // the query hit its row limit, so an older page may exist
}

// ActivityEvent is one event in the timeline's words, masked.
type ActivityEvent struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	What string    `json:"what"`
	Task *TaskRef  `json:"task,omitempty"`
}

// TaskRef names a task.
type TaskRef struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// next is the link to the page after this one: the same filters, before the last id.
func (p ActivityPage) next(base string, q ActivityQuery) string {
	if !p.More || p.Last == 0 {
		return ""
	}
	v := url.Values{"before": {strconv.FormatInt(p.Last, 10)}}
	if q.Task != 0 {
		v.Set("task", strconv.FormatInt(q.Task, 10))
	}
	if q.Group != "" {
		v.Set("group", q.Group)
	}
	return base + "?" + v.Encode()
}

// DecisionsView lists the moves that were decisions, and the last digest.
type DecisionsView struct {
	Decisions []DecisionLine `json:"decisions"`
	Digest    *DigestView    `json:"digest,omitempty"`
}

// DecisionLine is one decision: who took it, what, and the pull request it concerned.
type DecisionLine struct {
	At   time.Time `json:"at"`
	Task TaskRef   `json:"task"`
	Who  string    `json:"who"`
	What string    `json:"what"`
	From string    `json:"from"`
	To   string    `json:"to"`
	Link string    `json:"link,omitempty"`
}

// DigestView is the last morning digest as it was sent.
type DigestView struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Spend is the cost of jobs that ended in the window, for every tenant of the instance.
type Spend struct {
	Days       int             `json:"days"`
	Total      SpendLine       `json:"total"`
	ByDay      []SpendLine     `json:"by_day"`
	ByRole     []SpendLine     `json:"by_role"`
	ByModel    []SpendLine     `json:"by_model"`
	ByTenant   []SpendLine     `json:"by_tenant"`
	ByProvider []SpendProvider `json:"by_provider"`
	Tenant     string          `json:"tenant,omitempty"`
	ByTask     []SpendLine     `json:"by_task"`
	Shipped    Shipped         `json:"shipped"`
}

// SpendLine is a name and what it cost.
type SpendLine struct {
	Name    string  `json:"name"`
	CostUSD float64 `json:"cost_usd"`
	Tokens  int64   `json:"tokens"`
	Jobs    int64   `json:"jobs"`
}

// SpendProvider is a provider's cost; Subscription means the number is the API price of the tokens,
// not a charge.
type SpendProvider struct {
	Name         string  `json:"name"`
	CostUSD      float64 `json:"cost_usd"`
	Tokens       int64   `json:"tokens"`
	Jobs         int64   `json:"jobs"`
	Subscription bool    `json:"subscription"`
}

// Shipped is the median cost of a task that shipped, and what tasks that never shipped cost.
type Shipped struct {
	Tasks     int64   `json:"tasks"`
	MedianUSD float64 `json:"median_usd"`
	LostTasks int64   `json:"lost_tasks"`
	LostUSD   float64 `json:"lost_usd"`
}
