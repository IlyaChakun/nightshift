# An interrupt stops the journeys, and the doctor sees api/ and web/

Plan: `docs/plan/journeys/README.md`, item J14; source: the Mac upgrade of 2026-12-03. Runs on the owner's Mac, with `deploy/upgrade.sh` of a commit that holds J14.

1. Run `nightshift tenant doctor <tenant> --repo-dir <checkout>` on a tenant whose `go.mod` is in `api/` and `tsconfig.json` in `web/`, with `stack: [go, ts]`.
2. Run `deploy/upgrade.sh --check-only`; once the step `upgrade: journeys` prints, press Ctrl-C.

Expect: step 1 shows no "stack go" or "stack ts" warning. Step 2 ends within seconds, no `nightshift eval journeys` process stays in the development stack, the stable worker runs again (`scripts/stable.sh compose ps worker`), and no tag is made. Not proven on fakes: how the real `docker compose exec` client and the process in the container take the TERM; the cleanup's `dev stop` ends the process in any case.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: step 1 passed on a market-brain checkout at c44d85f, no "stack go" or "stack ts" warning. Not run: step 2 (the interrupt).

Run 2026-12-09 on `factory-stable-2026-12-09.2` (fe859be), by the Mac thread's result file (`live-round-2026-12-09.md` in the project files), read by the thread that records it; raw output in `~/nightshift-evals/2026-12-09/` on the Mac, not read (`J14-run.txt`): step 2 passed. An interrupt 8 s after `upgrade: journeys` ended the run in 7 s; no `deploy-*` container and no `eval journeys` process stayed, the stable worker was up, no tag was made. Found: the last line said the journeys "found defects" on a plain interrupt.

Where: stack
Status: passed 2026-12-09, `~/nightshift-evals/2026-12-09/J14-run.txt` on the Mac (step 1 on 2026-12-04)
