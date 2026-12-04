# A merge is promoted along the tenant's environments without a model

Plan: `docs/plan/environments/README.md`, item E3; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac.

1. On a tenant whose project releases with `compose-local`, add `environments: [{ name: local, promote: auto }]` to its `tenant.yaml` and restart the stable instance; leave `capabilities.release` as it is.
2. Merge one task and wait for its release.
3. Count the harness runs of that task after the merge with the door tool `task_timeline` or in the web UI.

Expect: the merge commit is live in `ns-<tenant>-prod` (`docker compose ls`), `book.deployments` has one row with `result` `released`, and the timeline shows no agent run after the merge. Not proven on fakes: the real engine, the deployer service and the conductor's train on a real merge.

Where: stack
Result so far: none

Status: pending
