# An interrupt stops the journeys, and the doctor sees api/ and web/

Plan: `docs/plan/journeys/README.md`, item J14; source: the Mac upgrade of 2026-12-03. Runs on the owner's Mac, with `deploy/upgrade.sh` of a commit that holds J14.

1. Run `nightshift tenant doctor <tenant> --repo-dir <checkout>` on a tenant whose `go.mod` is in `api/` and `tsconfig.json` in `web/`, with `stack: [go, ts]`.
2. Run `deploy/upgrade.sh --check-only`; once the step `upgrade: journeys` prints, press Ctrl-C.

Expect: step 1 shows no "stack go" or "stack ts" warning. Step 2 ends within seconds, no `nightshift eval journeys` process stays in the development stack, no container (`docker ps -a`), network or preview project of the development stack stays, the stable worker runs again (`scripts/stable.sh compose ps worker`), and no tag is made. Not proven on fakes: how the real `docker compose exec` client and the process in the container take the TERM; the cleanup's `dev stop` ends the process in any case.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: step 1 passed on a market-brain checkout at c44d85f, no "stack go" or "stack ts" warning. Not run: step 2 (the interrupt).

Run 2026-12-09 on `factory-stable-2026-12-09.2` (fe859be), by the Mac thread's result file (`live-round-2026-12-09.md` in the project files), read by the thread that records it; raw output in `~/nightshift-evals/2026-12-09/` on the Mac, not read (`J14-run.txt`): step 2 passed. An interrupt 8 s after `upgrade: journeys` ended the run in 7 s; no `deploy-*` container and no `eval journeys` process stayed, the stable worker was up, no tag was made. Found: the last line said the journeys "found defects" on a plain interrupt. Corrected the same day by the Mac thread: step 2 did not pass. The check counted running containers only; the interrupt left 12 stopped `deploy-*` containers, 9 `deploy_*` networks and a running preview stack, and the next upgrade's drill failed with "all predefined address pools have been fully subnetted" (`J14-leftovers.txt`). Run step 2 again on a commit where an interrupt removes the stack and its previews, and list stopped containers (`docker ps -a`), networks and compose projects.

Run 2026-12-09 on `factory-stable-2026-12-09.4` (505fbae), by the Mac thread's result file (`live-round-2026-12-09-20261209T133744-6ca3.md` in the project files), read by the thread that records it; raw output on the Mac, not read (`W9b-step5-run.txt`, `W9b-checkonly-505fbae.txt`): step 2 passed. An interrupt 8 s after `upgrade: journeys` ended the run in 10 s with "interrupted during the journeys on example-solo; nothing was tagged"; `docker ps -a`, `docker network ls` and `docker compose ls -a` showed no `deploy*` or `nscheck-*` entry, the stable worker was up, no tag was made, and the run had opened with "upgrade: leftovers of an earlier run".

Where: stack
Status: passed 2026-12-09, step 1 on 160b376 (2026-12-04), step 2 on 505fbae, by the Mac thread's result files
