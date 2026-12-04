# The tenant lists its environments and config validate checks the project

Plan: `docs/plan/environments/README.md`, item E1; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac.

1. In the real tenant's `tenant.yaml` on the stable instance, add `environments: [{ name: local, promote: auto }]`.
2. Run `nightshift config validate --config <instance dir> --tenant <name> --repo-dir <its checkout>` with the release that contains E1.
3. In a scratch copy of the checkout (not committed), move the release from `capabilities.release` to `environments: { staging: { release: <it> } }`, and run step 2 on that copy.

Expect: step 2 prints `ok:` for the instance and the checkout; a project that keeps `capabilities.release` reads it as the target of `local`, so no warning. Step 3 fails with `environment "staging": tenant <name> does not list it` and with "not deployed until promotion is built (plan item E3)". Not proven on fakes: the real tenant's files and the release binary.

Where: stack
Result so far: none

Status: pending
