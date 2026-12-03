# The conductor reads a finished job within seconds

Plan: `docs/plan/journeys/J6-conductor-wakes.md`; runs on the owner's Mac after an upgrade to a commit that holds J6.

1. Post a small task to the sandbox tenant (a chat idea), answer Lead, approve the spec.
2. Read it with `nightshift status --task <id>` and compare the timestamps.

Expect: each "job N done" is followed by the next event of the task (a reply, a handoff, a move, the next job) within 3 s, not 10–15 s; `checks -> review` and the Verifier job's `queued` follow within 3 s of each other. Not proven on fakes: the wake from the real jobs API in `nightshift serve`, and the load on the book of a one-second watch.

Where: stack
Status: pending
