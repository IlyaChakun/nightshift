# CI job history lands in the book for two tenants

Plan: `docs/plan/ci-health/README.md`, item CH1; design section 27 "CI health", ADR 0032. Runs on the owner's Mac stable instance, on a tag that holds CH1. Needs the `nightshift` tenant and a second real tenant (market-brain), both with the GitHub App's `actions: read` right.

1. After the upgrade let the conductor run for a few minutes: the first read takes the last 100 runs of each repository.
2. Count per repository: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT tenant, repo, count(*) FROM book.ci_runs GROUP BY 1, 2"` and the same for `book.ci_jobs`.
3. Pick one day and compare with the code host: `gh api "repos/<owner>/<repo>/actions/runs?status=completed&created=2026-12-02" --jq .total_count` against `SELECT count(*) FROM book.ci_runs WHERE repo = '<owner>/<repo>' AND run_created_at::date = '2026-12-02'`.
4. Check the read state: `SELECT tenant, repo, last_ok_at, last_error FROM book.ci_sources`.
5. Pick a run that was rerun (`gh api repos/<owner>/<repo>/actions/runs/<id>/jobs?filter=all`): its failed job and its passed rerun are two rows, a job the rerun copied is one.
6. Wait one hour: the log has no "ci history not read" error and the count follows new runs.

Expect: both tenants have rows, at most 100 runs each after the first read; the day's count equals the code host's listing (a run still going at the read is added at the next one); `last_error` is empty. An older App installation without `actions: read` shows an error text in `last_error`, no rows and a log line "ci history not read": that repository must read as unknown later, never as one without runs; if it happens, grant the right and read again. Not proven on fakes: real rerun copies (the twin scripts them), the rate cost of the first read of 100 runs (about 100 job calls per repository), and a 90-day prune on real rows.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: steps 1 to 4 passed. `book.ci_runs` holds 575 rows for the factory's tenant, 119 for market-brain and 153 for the sandbox; for 2026-12-02 the code host and the book agree for each repository (30, 305 and 26 runs); `last_error` is empty for all three. Not run: step 5 (a rerun) and step 6 (the hour without an error).

Where: outside
Status: pending
