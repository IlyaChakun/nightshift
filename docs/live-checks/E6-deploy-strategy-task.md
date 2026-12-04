# Adding an environment is a task Lead plans and the doctor checks

Plan: `docs/plan/environments/README.md`, item E6; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac on the tenant of E3b's check (`local` auto, `pilot` button).

1. Post the idea "add a smoke check and a rollback to the pilot environment" to the tenant.
2. Read Lead's spec card, then run `nightshift tenant doctor <tenant>` before and after the task's merge.

Expect: the spec names the target, the recipe path, the health check, the rollback, and the secret names and hosts (none for a local environment), and says the recipe change is blast radius `critical`. The task's blast radius is `critical` because it touches a recipe or a script under `environments.pilot`. Before the merge the doctor shows `warn  environment pilot` (no smoke check); after it, `ok    environment pilot`. Not proven by tests: that a real Lead loads the `add-environment` skill and follows it, and the blast radius of a real pull request.

Where: stack
Result so far: none

Status: pending
