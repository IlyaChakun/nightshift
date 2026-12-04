# A named environment is its own compose project

Plan: `docs/plan/environments/README.md`, item E2; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac, with E3 (the first code that releases to a named environment).

1. With a tenant whose project keeps `capabilities.release` (`compose-local`), merge one task.
2. After E3, with the same project's release moved to `environments.local`, merge another.

Expect: step 1 releases as before into `ns-<tenant>-prod` (`docker compose ls`). Step 2 brings up `ns-<tenant>-env-local` at the merge commit, and the deployer's work folder holds `<tenant>/env-local/`. Not proven on fakes: the real engine and the deployer service over HTTP with the new `env` field.

Where: stack
Result so far: none

Status: pending
