package dispatch

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
)

// specPart says which task of an expanded spec a book task stands for: the spec task id and how
// many tasks the spec made. The first task of a spec keeps the book task the spec was written on,
// so its own events carry the expansion; a task without one returns an empty id.
func specPart(events []bookdb.BookEvent, taskID int64) (id string, of int) {
	for _, e := range slices.Backward(events) {
		if e.Kind != eventSpecExpanded {
			continue
		}
		var p struct {
			Tasks map[string]int64 `json:"tasks"`
		}
		if json.Unmarshal(e.Payload, &p) != nil {
			return "", 0
		}
		for id, bt := range p.Tasks {
			if bt == taskID {
				return id, len(p.Tasks)
			}
		}
		return "", 0
	}
	return "", 0
}

// partNote tells Lead that the task is one of several made from an approved spec, so its answer to
// Builder (or to a Revisit) changes this task alone; empty for any other task.
func partNote(events []bookdb.BookEvent, taskID int64) string {
	id, of := specPart(events, taskID)
	if id == "" {
		return ""
	}
	return fmt.Sprintf("\n\nThis task is %s, one of the %d tasks of a spec the owner approved; the other tasks are queued on their own and keep that spec. "+
		"Decide what Builder asks yourself (skill `build-vs-buy`; record the choice in an ADR listed in `adr_paths`) and answer with an updated spec for %s alone: "+
		"exactly one entry in `tasks`, with no `depends_on`, `not_before` or `priority`, and only the criteria of this task. Ask the owner only what you cannot decide.", id, of, id)
}

// checkPartSpec refuses a new spec on a task of an expanded spec unless it is one task with no
// dependencies or schedule. The siblings already exist, so a spec with several tasks would make a
// second set of them, and a dependency would name a task this spec does not have.
func checkPartSpec(events []bookdb.BookEvent, taskID int64, spec json.RawMessage) error {
	id, of := specPart(events, taskID)
	if id == "" {
		return nil
	}
	tasks, err := specTasks(spec)
	if err != nil {
		return err
	}
	if len(tasks) != 1 {
		return fmt.Errorf("this task is %s of %d tasks the owner already approved, and the others are queued; the spec must have exactly one task, this one", id, of)
	}
	if t := tasks[0]; len(t.DependsOn) > 0 || t.scheduled() {
		return fmt.Errorf("this task is %s of %d tasks already queued in their order; give it no depends_on, not_before or priority", id, of)
	}
	return nil
}
