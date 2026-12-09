# Live checks that passed

> The entries of [`docs/plan/live-checks.md`](../../plan/live-checks.md) whose check passed on a real stack, kept with their evidence. An individual check keeps its result in its own file under `docs/live-checks/`. The final validation of 2026-12-04 is in [`final-2026-12-04.md`](final-2026-12-04.md).

## Deployer on a real Docker engine

- What: recipe lint as an allowlist (#330), a release that never turns healthy rolls back on its own (#353); phase 6 P4.
- Run: `docker compose --profile deploy up -d --build`; then the escape recipes of the first live run, one release whose stack stays unhealthy, and one plain task to a preview on 127.0.0.1.
- Expect: every escape recipe is refused before any container starts; the unhealthy release ends `rolled_back` without a person; the plain task leaves the preview gate with an evidence card.
- Status: passed 2026-11-28 on c3ce144 for the escapes and the rollback, through `deployer.Server` and the Runner: every escape refused, the unhealthy release ended `rolled_back` with production healthy on the previous revision (`~/nightshift-evals/2026-11-28/V2-escapes.txt`, `V2-release.txt`). A plain task (sandbox #60) went through the conductor and the preview to `release_done` (`V1-task60.txt`). Not run: the provider payload. The evidence card needs a chat thread, which a CLI task has none of: V4 (a Slack task) checks it, not a defect (coordinator, 2026-11-28).

## Quiet hours hold a release

- What: `schedule.quiet_hours` holds owner cards and production releases (#325).
- Run: set a window that contains now on a tenant whose repository has a release target; take a small task to the merge step; then move the window away. Repeat on a repository with no release target.
- Expect: no merge inside the window and the log line "release waits for the end of quiet hours"; the next tick after the window merges; without a release target it merges at once.
- Status: passed 2026-11-29 on a repository with a release target (sandbox task #72, `~/nightshift-evals/2026-11-29/quiet-hours-72.txt`, by the Mac thread's account, not read here). Without a release target, task #51 was released inside the window on 2026-11-26 on 0fa148c, as expected (`~/nightshift-evals/2026-11-26/quiet-no-release.txt`).

## Morning digest in Slack

- What: the digest that leads with results: a head, "What changed", "Plan", "Merged" with protected paths and unreviewed code listed, a conclusion that repeats nothing, times in the tenant's zone (#316, #324, #360, #365).
- Run: `nightshift digest <tenant> --send` on the stable instance, after the upgrade to a commit that holds #365.
- Expect: Slack renders the sections and dividers, with no raw markup and no cut message; times carry the tenant's zone; each plan line is the heading of a plan file with open items; when the conclusion counts unreviewed code or protected paths, "Merged" lists some of each; "Nothing waits for you" appears once; the links open the pull requests and the two searches.
- Status: passed 2026-11-29 on 5c33066. The owner read the digest in Slack and said it reads well; the line checks are in `docs/live-checks/V6-digest-health-review-plan.md`.

## Lead card labels in the chat language

- What: card buttons and texts follow the chat language; the spec card has kind `spec_for_approval` (#359; phase 5 C1).
- Run: one idea written in Russian in Slack, through a real Lead, to the spec card.
- Expect: every label on the question and spec cards is Russian and Slack renders them whole.
- Status: passed 2026-11-28 in V4 (tasks #1010, #1011), by the Mac thread's account; evidence `~/nightshift-evals/2026-11-28/V4-A-1010.txt` and `V4-B-1011.txt` on the Mac, not read by the thread that recorded it

## Approve hands the spec to Builder

- What: the Approve button on the spec card turns the spec into tasks and starts Builder (phase 3 item 18, #359).
- Run: press Approve on the spec card of the check above.
- Expect: the reply "Approved. Builder starts now." in the chat language, tasks in the book, a Builder job started; the task does not stay at the card.
- Status: passed 2026-11-28 in V4 (tasks #1010, #1011), by the Mac thread's account; evidence `~/nightshift-evals/2026-11-28/V4-A-1010.txt` and `V4-B-1011.txt` on the Mac, not read by the thread that recorded it

## Worker death sweeps leases

- What: a job whose worker died is leased again (`docs/status.md`).
- Run: `docker compose kill worker` during a Builder job, then start it.
- Expect: the job runs again once and the task ends; no task stays leased.
- Status: passed 2026-11-28 on c3ce144 (V3, task #61): the worker was killed at 13:38:40 UTC, attempt 2 ran at the lease expiry 13:43:25, the job finished over 2 attempts and the task was released at 13:47:55; nothing stayed leased (`~/nightshift-evals/2026-11-28/V3-worker-death-2.txt`). The stopped job escalated as `budget_exhausted` in another run; it is `job_failed` since this check.

## `make docker-lint` on an arm64 Mac

- What: `mise.lock` maps macOS arm64 to the x86_64 `hadolint` binary, which crashes there, so `make docker-lint` falls back to the official image of the same version when the local binary does not start. Checked on Linux only, with the binary absent.
- Run: in a shell without `mise activate`, `make tools` (the Makefile puts the mise tools on `PATH`), then `make docker-lint`, then `make verify` to the end.
- Expect: `hadolint --version` fails there; `make docker-lint` prints "using hadolint/hadolint:v" and the pin from `mise.toml`, exit 0; `docker-lint` and the rest of `make verify` finish. The `gitleaks dir` scan of the ignored `.env` may still fail (`docs/status.md`).
- Status: passed 2026-11-28 on a4dc6b8: `hadolint` segfaults, the fallback image v2.12.0 ran with rc 0, and `make verify` ended with rc 0 (`~/nightshift-evals/2026-11-28/V1-make.txt`). Not exercised: the `gitleaks` scan of `.env`.

## Short checks

| Check | Result | Evidence |
|---|---|---|
| Supervisor on `claude` (S1) | passed 2026-11-26; one long model message overshoots the limit | task #44, `docs/plan/mvp-followups/README.md` S1 |
| Task timeline (S2) | passed 2026-11-26 | task 1004 on 606ae8b, `docs/mvp/phase-5/README.md` S2 |
| Model and effort per role (S3) | passed 2026-11-26 | task #42, `docs/mvp/phase-5/README.md` S3 |
| HOME per tenant (#310) | passed 2026-11-26; isolation is by path only (M4 open) | `docs/plan/mvp-followups/README.md` M4 |
| Real Lead on the intake cases | passed 2026-11-26 on 6050f93, 5 of 5 by the Mac session's account | tasks #45–#49, `~/nightshift-evals/2026-11-26/lead-live.txt` |
| Restore, restart, no token, no egress | passed 2026-11-25, 22 of 22 | `make drill`, `docs/status.md` |
| Deployer refuses a recipe that reads another file | passed 2026-11-26 on 9342c90 | `~/nightshift-evals/2026-11-26/p370-service.txt` |
| Worker image size | passed 2026-11-26 on 0fa148c: `docker build --no-cache --target worker` gives 5.17 GB, 4.14 GB before (+1.03 GB) | `~/nightshift-evals/2026-11-26/worker-build.log` |
| Chromium starts as uid 20001 | passed 2026-11-26 on 0fa148c: Chromium 156.0.8078.108, `playwright-core` 1.56.1 | `~/nightshift-evals/2026-11-26/chromium-check.txt` |
| Pre-#310 shared HOME (phase 5 M5) | Passed 2026-11-26 on the Mac. The upgrade moved the two entries present. All three legacy paths are absent on the stable worker, the archive has uid 0 and mode 0700, and uid 20001 was refused a directory listing. | `~/nightshift-evals/2026-11-26/upgrade-63a5a80.log`, `legacy-home.txt` in the same directory |
| An upgrade reruns on the same commit (J13) | passed 2026-12-09 on 6f61a62 (step 1 on 2026-12-03) | `docs/live-checks/J13-upgrade-reruns.md` |
| An interrupt stops the journeys (J14) | passed 2026-12-09 on fe859be (step 1 on 2026-12-04); the last line says "found defects" on an interrupt | `docs/live-checks/J14-interrupt-and-doctor.md` |
| One subscription session across stacks (B3) | passed 2026-12-09 on fe859be, a real 8 s lock wait | `docs/live-checks/B3-shared-subscription-session.md` |
| Web UI fixes of the validation of 2026-12-03 (W9) | passed 2026-12-09 on fe859be, five findings | `docs/live-checks/W9-ui-validation-fixes.md` |
