# J6. The conductor reads a finished job at once, not at the next tick

State: open

Source: the owner, 2026-12-02 (speed up the checks), and the timeline of market-brain task 1037 that day. The conductor stepped each tenant's tasks only every 15 s, so each finished job, rejected reply and move waited for the next tick. Summed from the timeline's timestamps: 24 such waits, 284 s in all, between the idea at 10:00 and the pull request at 10:43 UTC. Around the Verifier: Builder's job ended 10:40:09, Verifier's job was queued 10:40:46 (37 s, two ticks); it ran 107 s; the task reached `human_review` 27 s after it ended. Owner messages waited too (up to 15 s).

What to do: each tenant's loop looks in the book every second for a new event of a person (an owner message, an approval, an edit), and the jobs API wakes the tenant's loop when one of its jobs' results is in the book; either starts a pass over the tenant's tasks at once, and a pass that moved a task is followed by another. At most four such passes run between two ticks. The conductor's own events and the worker's progress start none, so a retry that only writes an event (a failed preview, a failed Lead job) keeps its 15 s spacing, and the tracker, digest and health jobs keep the interval.

Check: T3 tests in `internal/control/dispatch/tick_wake_integration_test.go` (a person's event, a wake of the tenant, a move, the bound) and `internal/control/jobserver/completed_test.go`. Live: [`J6-conductor-wakes.md`](../../live-checks/J6-conductor-wakes.md).
