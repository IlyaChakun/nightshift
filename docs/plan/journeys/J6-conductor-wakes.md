# J6. The conductor reads a finished job at once, not at the next tick

State: open

Source: the owner, 2026-12-02 ("ускорить проверку"), and the timeline of market-brain task 1037 that day. The conductor stepped each tenant's tasks only every 15 s, so each finished job, rejected reply and move waited for the next tick. Summed from the timeline's timestamps: 24 such waits, 284 s in all, between the idea at 10:00 and the pull request at 10:43 UTC. Around the Verifier: Builder's job ended 10:40:09, Verifier's job was queued 10:40:46 (37 s, two ticks); it ran 107 s; the task reached `human_review` 27 s after it ended. Owner messages waited too (up to 15 s).

What to do: each tenant's loop watches the book every second for a new event of the tenant (an owner message, a move, a rejected reply) and the jobs API wakes it when a job's result is in the book; either starts a pass over the tenant's tasks at once. At most four such passes run between two ticks, so a step that writes an event on every pass cannot spin, and the tracker, digest and health jobs keep the 15 s interval.

Check: T3 tests in `internal/control/dispatch/tick_wake_integration_test.go` (an event, a wake, the bound) and `internal/control/jobserver/completed_test.go`. Live: [`J6-conductor-wakes.md`](../../live-checks/J6-conductor-wakes.md).
