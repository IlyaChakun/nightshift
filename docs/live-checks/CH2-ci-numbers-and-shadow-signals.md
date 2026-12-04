# CI numbers match the code host, and shadow signals are read

Plan: `docs/plan/ci-health/README.md`, item CH2; design section 27 "CI health", ADR 0032. Runs on the owner's Mac stable instance, on a tag that holds CH2, after CH1's check passed (`docs/live-checks/CH1-ci-job-history.md`), for the `nightshift` tenant and a second real tenant.

1. Run `scripts/stable.sh compose exec nightshift nightshift status` for each tenant. Each shows a `CI` line per repository: "learning, N of 30 runs", or the pull request wait (median, p90, change against before), the slowest job and flaky jobs; an unreadable repository shows "unknown".
2. Recompute one job by hand: list its last 10 successful first attempts with `gh api "repos/<owner>/<repo>/actions/runs/<id>/jobs?filter=all"` (start and end of the job), then take the median and the p90 (nearest rank) and compare with the line. The line's wait is first job start to last job end of the first attempt of a pull request run whose jobs all passed.
3. Read the Monday morning summary of both tenants: the same lines are there on Monday only; on other days only a new signal is named.
4. Read the door's `counters` tool in a claude.ai project: the `ci` part has the same numbers.
5. List the signals recorded so far: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT created_at, payload FROM book.events WHERE kind = 'ci.signal' ORDER BY id"`. For each, a person or a thread reads the runs behind it and writes one line below: true (the level really changed, or the job really flipped) or false (a code host incident, an expected change).

Expect: the numbers equal the hand calculation to the second; a repository with fewer than 30 runs shows "learning" and raises nothing; no task is opened by a signal. CH3 starts only after 14 days of this or 5 signals read, and not when more than 1 in 5 was false; then the thresholds in `internal/observability/summary/cihealth.go` are tuned first. Not proven on fakes: real rerun data in a Monday digest, the thresholds themselves (chosen, not measured), and that a young tenant stays quiet.

Signals read: none yet.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: step 4 in part. The door's `counters` returns a `ci` part for the factory's tenant (median wait 472.5 s, flaky job `verify / ci-ok`). The CLI `status` printed no `CI` line there, so step 1 could not be read as written; whether the line belongs to the CLI or only to chat is open. Not run: steps 2, 3 and 5.

Where: outside
Status: pending
