# A switch drains the old worker before the new release starts

Plan: `docs/plan/upgrades/README.md`, item B1; source: the owner, 2026-12-03 (ADR 0036). Runs on the owner's Mac.

1. The running stable release must hold B1 (its `internal/execution/runner/runner.go` has `worker drained`). If it does not, the first upgrade onto B1 only installs it; run the check at the upgrade after.
2. While a job runs on the stable worker (`scripts/stable.sh compose exec -T postgres psql -U postgres -d book -tAc "SELECT id, role FROM book.jobs WHERE state = 'running'"` shows one), run `deploy/upgrade.sh` or `scripts/stable.sh up <new tag>`.

Expect: the output shows `stable: draining the worker of <old tag>`, then `stable: the worker of <old tag> is stopped` only after that job's state is `done` or `failed` in the book with its first attempt; the worker's log holds `worker drained`; the new release's worker takes the next queued job. Not proven on fakes: how the real `docker compose kill -s SIGUSR1` reaches the worker process and how long a real job takes to drain.

Where: stack
Status: passed 2026-12-04 on factory-stable-2026-12-04 (5164b44), by the Mac thread's account: job 311 ran on the old worker through the switch, the output showed "draining" then "stopped", the new worker took job 312 (`~/nightshift-evals/2026-12-04/B-checks.md` on the Mac). Not captured: the old worker's `worker drained` log line.
