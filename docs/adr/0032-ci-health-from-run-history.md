---
status: accepted
date: 2026-12-02
---

# CI health is measured by code against the repository's own history

## Context and Problem Statement

The owner noticed slow CI by watching it; the factory did not. Nothing records how long a tenant's checks take, how often they are rerun or which job fails and then passes on the same commit, for the factory's repository or any tenant's. The owner asked for a way to see it and to have Lead propose fixes, without noise for a tenant that has few runs (2026-12-02).

## Considered Options

- Keep it as is: a person notices
- Lead reviews CI on a schedule, every N pull requests
- Code collects and judges; Lead is asked only when a signal is confirmed (chosen)
- A hosted CI analytics service

## Decision Outcome

Chosen option: "Code collects and judges", because run history is numbers the code host already gives, so collecting and judging cost API calls and SQL, and a model is paid only for the part that needs judgment: what to change.

- **Source.** GitHub Actions workflow runs and their jobs, every attempt, read by `nightshift` with the App's existing `actions: read` right and stored in the book. No new secret, egress host or service.
- **Slow is relative.** A job is compared with its own earlier runs: the median of its last 10 successful first attempts against the median of the 30 before them. A fixed ceiling on how long a pull request waits covers a slow drift the moving baseline would absorb.
- **Quiet while learning.** A series with fewer than 30 samples is reported as learning and raises nothing. A slow signal must still hold after 5 more runs before it counts. This also rides out a code host incident without a status feed, which would be a new egress host.
- **Flaky is a fact, not a guess.** A job that failed and then passed in a later attempt of the same run changed its answer on one commit.
- **Shadow first.** Signals are recorded and shown in the digest before any of them opens a task; tasks start after a person has read the shadow signals of real repositories.
- **One path to the owner.** Numbers go in the morning digest weekly; a confirmed signal becomes a health task that Lead answers in the tenant's channel. No new message kind and no page: slow CI is never urgent.

The numbers (10, 30, 5, 30%, 30 seconds, 10 minutes, 3 of 30) are chosen, not measured; the shadow period is where they are tuned. Details: design section 27.

### Consequences

- Good: the factory's repository and every tenant are measured by the same code, since Nightshift is a tenant of itself.
- Good: no cost per pull request beyond a few API calls.
- Bad: a tenant whose CI is not GitHub Actions gets no numbers. Check runs are the fallback when one appears.
- Bad: flakiness is seen per job, not per test. Per-test data needs test reports from the tenant's CI.
- Bad: after a level change the baseline adapts in about 40 runs, so a slow-down nobody acts on stops being reported as slow; the ceiling and the weekly trend still show it.

## Pros and Cons of the Options

### Lead reviews CI on a schedule

- Good: no detector to build.
- Bad: tokens are spent when nothing is wrong, the verdict varies from run to run, and Lead has no code host access, so code must collect the data anyway.

### A hosted CI analytics service

- Good: per-test flakiness and dashboards exist.
- Bad: a new account, cost and egress host, and tenant data leaves the instance.

## More Information

- The jobs endpoint returns every attempt with `filter=all` ([GitHub REST, workflow jobs](https://docs.github.com/en/rest/actions/workflow-jobs), search summary read 2026-12-02). Checked on this repository on 2026-12-02: run 46946946553 gave 12 jobs for two attempts, with `test` failed in attempt 1 and passed in attempt 2; jobs the rerun skipped came back as copies with the same start time.
- "Passed and failed on the same commit" as the definition of flaky: `docs/prior-art.md`.
