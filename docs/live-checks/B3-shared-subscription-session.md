# Checks run while the stable worker keeps working

Plan: `docs/plan/upgrades/README.md`, item B3; source: the owner, 2026-12-03, who chose a shared subscription queue (ADR 0036). Runs on the owner's Mac.

1. The running stable worker must mount the lock: `docker inspect $(scripts/stable.sh compose ps -q worker) --format '{{range .Mounts}}{{.Name}} {{end}}'` shows `nightshift-sublease`. If not, the first upgrade onto B3 installs it, still with the pause; run the check at the next one.
2. Queue a small task on a real tenant, then run `deploy/upgrade.sh --check-only` while its jobs run.

Expect: the output shows `the stable worker keeps working`, never `pause the stable worker`; the tenant task moves on during the check; `docker volume inspect nightshift-sublease` exists; at no moment do both workers run a subscription session (worker logs `waited for the subscription lock` when one waited, and each wait sits between `worker.lease.waiting` and `worker.lease.waited` events in its book); the journeys pass. After the check, `docker volume ls` still lists `nightshift-sublease` (the drill's `down -v` left it). Not proven on fakes: `flock` across two containers on one Docker Desktop volume, an external volume with Compose, and the journeys' bounds with real waits.

Where: stack
Status: pending
