# N18. Lead prepares the first code step of a project

State: open

Progress: the owner asked for it on 2026-12-02. Built: a `needs_research` stop on the first task of a spec with several tasks goes back to Lead, whose answer must be a spec for that task alone, and the Verifier gets that spec; Lead's prompt lists the protected paths and the tools `mise.toml` pins, and a spec that gives Builder a protected change goes back once, then reaches the owner with the paths named. Open: a sibling task's `needs_research` still escalates. Live check pending.

Source: live run on the market-brain tenant, 2026-12-02 (task #1038, step 0.1.1 of phase 1). Builder stopped after 25 seconds: the spec chose no Postgres driver or migration tool, and the worker had no Go because the project's `mise.toml` pinned nothing. Two defects showed:

1. The stop went to the owner as an escalation, because a task made from a spec with several tasks never went back to Lead (`internal/control/dispatch/research.go`). The owner had to press Revisit for Lead to write the ADR.
2. Lead's spec asked Builder for changes to `Makefile`, `.github/`, `mise.toml` and `.nightshift/project.yaml`, which the constitution rejects (`internal/assurance/policy/constitution.go`), and did not say that the project pins no toolchain. The owner caught it with Edit; the toolchain gap surfaced only when Builder stopped.

What to do:

- The first task of an expanded spec goes back to Lead on `needs_research`, as a single task does. Lead's new spec has exactly one task with no dependencies or schedule, so the queued siblings stay as they are; a spec with more goes back to Lead. A sibling without owner words still escalates.
- Lead's prompt lists the project's protected paths and what `mise.toml` pins. A task that needs a protected change keeps it out of Builder's work and carries the exact change for the owner to apply in a separate pull request; a code task in a project that pins no toolchain is preceded by that change.

Check: T4 on Postgres, a three-task spec whose first task stops with `needs_research` reaches Lead, a three-task answer goes back, a one-task answer reaches the owner and Builder, the siblings stay two; Lead's prompt names the protected paths and the pinned tools; the criteria of spec v4 of #1038 go back once and then show the paths on the card, those of v7 pass. Live: [`N18-lead-first-code-step.md`](../../live-checks/N18-lead-first-code-step.md).
