// Package toolset names the MCP door's tools and says which only read. It is a leaf, so the read
// API can list the tools without importing the door that acts on them.
package toolset

// Tool names.
const (
	TaskAdd = "task_add"
	Status  = "status"
	Inbox   = "inbox"
	Reply   = "reply"
	Approve = "approve"
	// The other buttons of a spec card.
	Edit   = "edit"
	Reject = "reject"
	// Decisions on a task that stopped: the buttons of its Decision needed card.
	Continue = "continue"
	Revisit  = "revisit"
	Cancel   = "cancel"
	// Read tools: they show what the book holds and change nothing.
	Timeline = "task_timeline"
	Digest   = "digest"
	Counters = "counters"
	Recent   = "recent"
	Search   = "search"
	Memory   = "memory"
)

// All lists every tool name, as `mcp.tools_off` in tenant.yaml may name them.
func All() []string {
	return []string{
		TaskAdd, Status, Inbox, Reply, Approve, Edit, Reject, Continue, Revisit, Cancel,
		Timeline, Digest, Counters, Recent, Search, Memory,
	}
}

// Reads reports whether the tool only reads; every other tool starts a task or takes a decision.
func Reads(name string) bool {
	switch name {
	case Status, Inbox, Timeline, Digest, Counters, Recent, Search, Memory:
		return true
	}
	return false
}
