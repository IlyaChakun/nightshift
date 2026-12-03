---
status: accepted
date: 2026-12-03
---

# Upgrade the stable instance without pausing tenant work

## Context and Problem Statement

`deploy/upgrade.sh` stops the stable worker for the whole check, because `claude-sub` allows one session at a time across both stacks (design section 12): on 2026-12-03 a market-brain Lead job waited about 37 minutes (the Mac thread's measure), and the runbook bounds the pause at about 2.5 hours (an estimate). The switch itself recreates the worker, which cuts off a running job; the job comes back only when its lease ends. A frontend-only change waits for a full upgrade. The owner asked for a blue-green upgrade on 2026-12-03 and chose a shared subscription queue over checks on a paid API key.

## Considered Options

- A shared subscription lease between the stacks, a drained switch and a UI-only path (chosen)
- Checks on an API key, so both stacks run at once
- Keep the pause; upgrade only when the tenants' queues are empty
- Two stable workers side by side on one book during the switch

## Decision Outcome

Chosen option: "a shared lease, a drained switch and a UI-only path", because it keeps one subscription session, costs nothing and leaves tenant work running, with no new service.

| Part | Decision |
|---|---|
| Lease | `deploy/docker-compose.sublease.yml`, which `scripts/stable.sh` and `deploy/upgrade.sh` add, mounts the external Docker volume `nightshift-sublease` into both stacks' workers; the scripts create it, so no stack's `down -v` removes it. Before a job of a subscription provider starts its CLI, the runner takes an exclusive `flock` on its harness and auth's file there and holds it until the CLI ends; the job's heartbeat keeps its lease meanwhile, and the stall timer starts after the lock. `lease.waiting` and `lease.waited` job events bracket a wait, so the journey checks and the sandbox task's timeout leave it out, an open wait included. `deploy/upgrade.sh` stops pausing the stable worker once the running stable worker mounts the volume and the checked commit has the file. |
| Drain | `SIGUSR1` to the worker: the running job finishes and delivers, no job is claimed after it, and the worker logs `worker drained` (`runner.DrainedMsg`). `scripts/stable.sh up` drains the old release's worker after the build and before the switch, waits up to `NIGHTSHIFT_DRAIN_SECONDS` (default 3600), then stops it. A release older than the drain, or a job past the timeout, is cut off as before. Rollback is `up <previous>`, so it drains the same way. |
| UI only | `scripts/stable.sh ui <tag>` builds and restarts only the `ui` service from a tag; `deploy/upgrade.sh --ui-only` tags a `main` commit whose difference to the running tag lies only under `ui/` and `deploy/ui/`, after CI and the UI image check. |
| Book | Migrations only add (`internal/data/book/migrations_test.go` refuses drop, rename and type changes), so the old worker's control plane reads a newer book during a rollback. |

### Consequences

- Good: tenant jobs keep running during the check; a switch cuts no job off; a UI fix ships without journeys.
- Good: the one-session rule now holds across stacks by a lock, not only by a stopped worker.
- Bad: jobs of the two stacks queue on one session, so the check runs longer while a tenant is busy, and a tenant job waits for a journey job.
- Bad: `flock` does not queue fairly; with two workers one may take the lock twice in a row.
- Neutral: a drain waits for the longest job of the moment, bounded by the timeout.
- Neutral: only worker jobs take the lock; a person's own `nightshift eval run` or `check` on the subscription does not.

## Pros and Cons of the Options

### Checks on an API key

- Good: both stacks run at full speed; journey timings stay as measured.
- Bad: every upgrade spends API credits (an estimate: three journeys and a sandbox task, priced like the A/B task at $8.90); the owner declined it on 2026-12-03.

### Keep the pause

- Good: no change to the checks.
- Bad: tenant work waits for the check, and the owner must time each upgrade.

### Two stable workers during the switch

- Good: the new worker could start before the old one ends.
- Bad: with `concurrency: 1` the book gives the second worker no subscription job while the first runs one, so it gains nothing over a drain and needs a second service definition.
