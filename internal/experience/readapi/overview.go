package readapi

import "time"

// Overview answers "what needs me and what runs now" for one tenant.
type Overview struct {
	Version string    `json:"version"`
	Waiting []Waiting `json:"waiting"`
	Running []Running `json:"running"`
	Day     Day       `json:"day"`
	Lead    Lead      `json:"lead"`
	CI      CI        `json:"ci"`
}

// Waiting is a card for the owner: what it says, and where it is answered. No button.
type Waiting struct {
	Task  TaskItem  `json:"task"`
	Since time.Time `json:"since"`
	Text  string    `json:"text"`
	Where string    `json:"where"`
}

// Running is a job a worker holds now.
type Running struct {
	Role  string    `json:"role"`
	Task  string    `json:"task"`
	Since time.Time `json:"since"`
}

// Day is the last 24 hours in numbers.
type Day struct {
	TasksCreated  int64   `json:"tasks_created"`
	TasksFinished int64   `json:"tasks_finished"`
	Jobs          int64   `json:"jobs"`
	Tokens        int64   `json:"tokens"`
	CostUSD       float64 `json:"cost_usd"`
	EstimatedUSD  float64 `json:"estimated_usd"` // part of CostUSD run on a subscription: an API-price estimate, not a charge
	LimitHits     int64   `json:"limit_hits"`
}

// Lead is how often Lead's spec needed a correction in the last 24 hours.
type Lead struct {
	Specs    int64 `json:"specs"`
	Clean    int64 `json:"clean"`
	Edits    int64 `json:"edits"`
	Revisits int64 `json:"revisits"`
	SentBack int64 `json:"sent_back"`
}

// CI is the tenant's CI numbers.
type CI struct {
	Repos   []CIRepo   `json:"repos"`
	Signals []CISignal `json:"signals"`
}

// CIRepo is one repository's CI.
type CIRepo struct {
	Repo     string   `json:"repo"`
	Runs     int64    `json:"runs"`
	Learning bool     `json:"learning"`
	Unknown  string   `json:"unknown,omitempty"`
	Flaky    []string `json:"flaky"`
}

// CISignal is something the CI judge raised now.
type CISignal struct {
	Repo     string  `json:"repo"`
	Workflow string  `json:"workflow"`
	Job      string  `json:"job,omitempty"`
	Kind     string  `json:"kind"`
	State    string  `json:"state"`
	Recent   float64 `json:"recent_seconds,omitempty"`
}

// Health is what the factory records about itself; a signal it does not record says so.
type Health struct {
	Signals []Signal `json:"signals"`
}

// Signal is one health fact: when it last happened or its value, or that it is not recorded.
type Signal struct {
	Name     string     `json:"name"`
	Recorded bool       `json:"recorded"`
	At       *time.Time `json:"at,omitempty"`
	Text     string     `json:"text,omitempty"`
}

// Memory is what the factory keeps for a tenant.
type Memory struct {
	Facts    []Fact `json:"facts"`
	Outcomes []Note `json:"outcomes"`
	Notes    []Note `json:"notes"`
	Lessons  []Note `json:"lessons"`
}

// Fact is a line of the project memory page; Expires is absent when pinned.
type Fact struct {
	Text    string     `json:"text"`
	Source  string     `json:"source"`
	Expires *time.Time `json:"expires,omitempty"`
}

// Note is a document of the knowledge store; Unverified is true when an agent wrote it and no
// person approved it.
type Note struct {
	Title      string    `json:"title"`
	Text       string    `json:"text"`
	At         time.Time `json:"at"`
	Unverified bool      `json:"unverified"`
}

// Found is a search hit as the doors show it.
type Found struct {
	Title      string    `json:"title"`
	Kind       string    `json:"kind"`
	Quote      string    `json:"quote"`
	At         time.Time `json:"at"`
	Unverified bool      `json:"unverified"`
}

// Instance answers "what is the whole factory doing": one row per tenant, whichever tenant the
// reader looks at.
type Instance struct {
	Version string           `json:"version"`
	Tenants []InstanceTenant `json:"tenants"`
}

// InstanceTenant is a tenant's row of the instance overview.
type InstanceTenant struct {
	Name         string     `json:"name"`
	Waiting      int        `json:"waiting"`
	Running      int        `json:"running"`
	TasksCreated int64      `json:"tasks_created"`
	Jobs         int64      `json:"jobs"`
	CostUSD      float64    `json:"cost_usd"`
	EstimatedUSD float64    `json:"estimated_usd"`
	LastActivity *time.Time `json:"last_activity,omitempty"`
}
