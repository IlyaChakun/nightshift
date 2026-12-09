# A UI-only change restarts only the web UI

Plan: `docs/plan/upgrades/README.md`, item B2; source: the owner, 2026-12-03 (ADR 0036). Runs on the owner's Mac.

1. On a `main` commit whose difference to the running tag lies only under `ui/` or `deploy/ui/`, run `deploy/upgrade.sh --ui-only <commit>` while the stable worker runs a job.
2. On a commit that also changes a file elsewhere, run it again.

Expect: step 1 tags the commit, `scripts/stable.sh compose ps` shows only `ui` recreated (the `nightshift` and `worker` containers keep their start time), the job goes on, <http://127.0.0.1:3100> shows the change, `~/.nightshift/stable/ui` holds the new tag, `scripts/stable.sh current` the old one. Step 2 stops with "changes more than the web UI" and tags nothing. Not proven on fakes: the real build of the `ui` stage, `--no-deps` on a running project, and the answer on port 3100.

Not run 2026-12-09: no UI-only commit on `main` after the running tag.

Where: stack
Result so far: step 1 waits for a UI-only commit on `main`; step 2 passed 2026-12-04 on 5164b44: `--ui-only` refused a commit outside the UI, `~/nightshift-evals/2026-12-04/B-checks.md` on the Mac

Status: pending
