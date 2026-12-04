# Adding an environment is a task Lead plans and the doctor checks

Plan: `docs/plan/environments/README.md`, item E6; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac on the tenant of E3b's check (`local` auto, `pilot` button).

1. Run `nightshift tenant doctor <tenant>` and note the `environment` lines.
2. Post the idea "add a health check to the pilot recipe" to the tenant and read Lead's spec card.
3. In a copy of the tenant's project.yaml, set `environments.pilot.release` to a project command and run the doctor again.

Expect: step 1 shows `ok    environment pilot: deploys with <recipe>` for each environment with a compose-local target and `warn` for one without a target. In step 2 the spec names the target, the recipe path, the health check as a compose `healthcheck`, the automatic rollback, and secret names and hosts (none for a local environment); any project.yaml change is listed as the owner's step, not a Builder task; the pull request's blast radius is `critical`. Step 3 shows `fail  environment pilot: the deployer cannot run this release`. Not proven by tests: that a real Lead loads the `add-environment` skill and follows it, and the blast radius of a real pull request.

Where: stack
Result so far: none

Status: pending
