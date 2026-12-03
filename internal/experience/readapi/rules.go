package readapi

// Rules are the standards cards per stack and how often each rule caught something.
type Rules struct {
	Days   int         `json:"days"`
	Stacks []RuleStack `json:"stacks"`
	// Other are rules that raised findings but have no card in /standards (gates, checks).
	Other []RuleCount `json:"other"`
}

// RuleStack is the cards of one stack or discipline ("all" holds the ones for every project).
type RuleStack struct {
	Stack string     `json:"stack"`
	Cards []RuleCard `json:"cards"`
}

// RuleCard is one active rule card.
type RuleCard struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Enforcement string `json:"enforcement"`
	Severity    string `json:"severity"`
	Findings    int64  `json:"findings"`
}

// RuleCount is a rule and its findings.
type RuleCount struct {
	Rule     string `json:"rule"`
	Findings int64  `json:"findings"`
}

// Tools is what the MCP door offers and what each role reaches.
type Tools struct {
	Tools []Tool      `json:"tools"`
	Roles []RoleReach `json:"roles"`
}

// Tool is one door tool: whether it only reads, and the tenants that switched it off.
type Tool struct {
	Name string   `json:"name"`
	Kind string   `json:"kind"`
	Off  []string `json:"off"`
}

// RoleReach is what a role touches: the repository (a worktree it may write, read only, or none)
// and its skills.
type RoleReach struct {
	Name       string   `json:"name"`
	Repository string   `json:"repository"`
	Skills     []string `json:"skills"`
}
