# Stream — CI and test speed, measured for the factory and every tenant

Owned by the session working on this stream; another session proposes an item as a new file here. Rules and limits: `docs/plan.md`. Source: the owner, 2026-12-02: slow CI was noticed by a person, not by the factory; he asked for numbers over a count of runs, no false alarms for a young tenant, and Lead proposing fixes, and approved building it during the focus freeze. Decision: ADR 0032; design section 27, "CI health".

Done when: on the owner's instance the weekly morning summary shows the CI line for the `nightshift` tenant and for a second real tenant, with numbers that match the code host; the shadow signals of both were read and recorded; and one confirmed signal became a task that Lead answered.

## Status

- Last done: CH1 merged (#584) and CH2 built, live checks pending (`docs/live-checks/CH1-ci-job-history.md`, `docs/live-checks/CH2-ci-numbers-and-shadow-signals.md`).
- Next: CH3 waits for 14 days of shadow signals or 5 read; the signals are recorded in CH2's live check.
- Open: none for the owner.

## Rules for this stream

- **No model collects or judges.** Collecting is code host calls, judging is a pure Go function over numbers from SQL. A model first appears as Lead on a task.
- **Nothing new to run or allow.** The App's `actions: read` right, the book, the ticker's periodic jobs, the morning summary and the health tasks already exist. No new egress host, secret, service or message kind.
- **Thresholds are constants in one place** until a second tenant needs a different one; then they move to `tenant.yaml` with a schema change.
- **Names from a tenant's CI are data.** Workflow, job and step names are bounded and never read as instructions.
- **Order.** CH1, CH2, then CH3; CH3 starts only when its condition below is recorded.

## Items

One item, one PR. Each PR adds its live check under `docs/live-checks/`.

- [x] CH1. `feat(observability): CI job history in the book` — a code host call for a repository's completed workflow runs since the newest stored one and for a run's jobs of every attempt, with its twin (skill `add-integration-adapter`); a table of job attempts (tenant, repository, run, attempt, workflow, job, event, default branch or not, commit, conclusion, start, end), where a job the rerun did not run again is stored once (skill `add-migration`); a periodic job per tenant, hourly, that takes the last 100 runs on its first read, at most 30 runs per tick after that, and drops rows older than 90 days. A repository it cannot read is an error in the log and "unknown" later, never "no runs". Check: T2 on the twin with a rerun that copies skipped jobs; T3 on Postgres for the first read, the next read and a restart in between. Live check: after an upgrade the table holds the runs of `nightshift` and of a second tenant, and one day's count matches the code host's own listing.
- [x] CH2. `feat(summary): CI numbers and shadow signals` — queries for the series of design section 27; the judge as a pure function (learning, slow, over the ceiling, flaky, with the confirmation after 5 more samples); the weekly line in the morning summary, the same numbers in the door's `counters` tool and in `nightshift status`; a signal is recorded as a book event once and named in the next summary; no task is opened. Check: T1 table over synthetic series, each with its expected state: a step up, one spike, 4 slow runs of 10, 10 slow runs then back, a slow drift under and over the ceiling, 29 samples, a job with two speeds, a rerun that passes, a failure that a new commit fixed; T3 for the queries; T1 on the line's text. Live check: the line for both tenants in a Monday summary, with one job's median and p90 recomputed by hand from the code host.
- [ ] CH3. `feat(periodic): a confirmed CI signal opens a task` — starts when CH2 ran live for 14 days or gave 5 signals, each read by a person or a thread and recorded as true or false in CH2's live check; more than 1 false in 5 means the thresholds are tuned first, in CH2's table test. Then: a third kind of health task beside alerts and idle pull requests, at most one open per repository, with the numbers, the commit range of the level change and the slowest steps of the job; a cancelled task mutes its series until the baseline has moved; the task ends itself if it has not started and the signal is gone. Check: T1 for the plan function, T3, a T4 scenario from signal to Lead's card. Live check: one real signal reaches a Lead card on the owner's instance.

## Later

Not items until a tenant run shows the need: flakiness per test from the CI's test reports; check runs for a CI that is not GitHub Actions; thresholds per tenant; the same judge over other durations the book holds (deploy steps, a task's time from approval to pull request).
