# Checks run while the stable worker keeps working

Plan: `docs/plan/upgrades/README.md`, item B3; source: the owner, 2026-12-03, who chose a shared subscription queue (ADR 0036). Runs on the owner's Mac.

1. The running stable worker must mount the lock: `docker inspect $(scripts/stable.sh compose ps -q worker) --format '{{range .Mounts}}{{.Name}} {{end}}'` shows `nightshift-sublease`. If not, the first upgrade onto B3 installs it, still with the pause; run the check at the next one.
2. Queue a small task on a real tenant, then run `deploy/upgrade.sh --check-only` while its jobs run.

Expect: the output shows `the stable worker keeps working`, never `pause the stable worker`; the tenant task moves on during the check; `docker volume inspect nightshift-sublease` exists; at no moment do both workers run a subscription session (worker logs `waited for the subscription lock` when one waited, and each wait sits between `worker.lease.waiting` and `worker.lease.waited` events in its book); the journeys pass. After the check, `docker volume ls` still lists `nightshift-sublease` (the drill's `down -v` left it). Not proven on fakes: `flock` across two containers on one Docker Desktop volume, an external volume with Compose, and the journeys' bounds with real waits.

Run 2026-12-09 on `factory-stable-2026-12-09.2` (fe859be), by the Mac thread's result file (`live-round-2026-12-09.md` in the project files), read by the thread that records it; raw output in `~/nightshift-evals/2026-12-09/` on the Mac, not read: a real lock wait passed. The stable job of task 1084 waited 8 s for the development stack's sandbox task (`worker.lease.waiting`, then `worker.lease.waited` with 8 seconds; the worker log says "waited for the subscription lock"); the upgrade printed "the stable worker keeps working"; the volume `nightshift-sublease` stayed.

Where: stack
Result so far (a real lock wait is still owed): partly passed 2026-12-04 on factory-stable-2026-12-04 (5164b44): the check ran with no pause and `example-solo` task #1064 reached `released` meanwhile (`~/nightshift-evals/2026-12-04/B-checks.md` on the Mac). Pending: a real wait for the lock; that run had no `worker.lease.*` event, so `flock` across the two containers is still unproven. Found: the upgrade ran from a checkout at c3a871d, older than the release, which was built without its version; `deploy/upgrade.sh` now refuses an older checkout. Read again 2026-12-04 on `factory-stable-2026-12-04.2` (160b376): the worker mounts `nightshift-sublease`, and the book still holds no `worker.lease.*` event (by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read).

Status: passed 2026-12-09, book events of task 1084 and `~/nightshift-evals/2026-12-09/J14-B3-checkonly-fe859be.txt` on the Mac
