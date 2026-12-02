# C14. Install declared dependencies under control

State: open

Source: owner, 2026-12-02, who asked for it (the tenants stream session adds it to its README; project thread "Control which sites the factory installs from"): installing a project's declared dependencies is normal; the factory needs a mechanism that controls where they come from. Trigger: a tenant task stopped in the toolchain install on `unofficial-builds.nodejs.org`, and the card said only "the Builder job ended with error". Decision: ADR 0030.

- [x] C14a. `fix(toolchain): resolve the worker's platform only; a failed install names its hosts` — `MISE_LOCKFILE_PLATFORMS` in the toolchain service and the runner; the job's error and the escalation card name the hosts of failed downloads; T1, T2. Built; [live check pending](../../live-checks/C14-declared-dependencies.md).
- [ ] C14b. `chore(deploy): drop unofficial-builds.nodejs.org from the install list` — after the C14a live check passes; strengthening, no owner question.
- [x] C14c. `feat(tenant): doctor warns about a mise.toml without mise.lock` — the warning's fix is `mise lock --platform linux-x64,linux-arm64` plus the owner's own platform, so tool archives get checksum pins; T1. Built; live check pending (C14 step 4).
- [ ] C14d. `feat(onboard): the onboarding PR proposes mise.lock` — when C6 (frozen) resumes: `tenant init` lists the `mise lock` command among the files a person commits.

Check: `go test ./internal/execution/toolchain/ ./internal/execution/runner/ ./internal/customization/onboard/`, `TestAFailedJobCardNamesTheWorkersReason`; live: the C14 check.
