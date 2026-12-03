# The done line credits the checks CI ran

- What. [J15](../plan/journeys/J15-live-check-gap.md) step 2: when a task's pull request merges, its chat thread says which checks passed on the merged head, so the owner sees that CI ran what Builder's worker cannot.
- Run. Release a small task on a tenant whose CI has green check runs; read the "Done" line in its thread.
- Expect. "Done: pull request #N is merged. CI passed on the merged head: `NAMES`." with at most six names sorted, then "and K more". No line when a check failed or none reported.

Where: outside
Status: pending
