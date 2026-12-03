# Onboarding a new tenant

`nightshift tenant init` without `--discover` validates the interview's drafts, puts `tenant.yaml` in place and opens the onboarding pull request with the blast radius file, `AGENTS.md`, `LEARNINGS.md` and, for a repository without CI, a workflow draft a person commits. `tenant doctor` fails on a missing blast radius file or missing CI. Checked on twins only: `TestOnboardANewTenantEndToEnd` (a repository with only a README, the GitHub twin, the doctor on the pushed branch) and the `onboard` package tests.

On the owner's Mac, with a new repository that has only a README and the factory's App installed on it:

1. `nightshift tenant init <name> --discover --repo-dir <checkout>`, then the `onboard-tenant` skill on `tenants/<name>/onboarding/`.
2. `nightshift tenant init <name> --repo-dir <checkout> --open-pr <owner>/<repo>`: exit 0, one draft PR with `.nightshift/project.yaml`, `.nightshift/blast-radius.yaml`, `AGENTS.md`, `LEARNINGS.md`; its text carries the CI workflow.
3. Commit the workflow, merge the PR, restart `nightshift`; `nightshift tenant doctor <name> --repo-dir <checkout of main>`: no FAIL line.
4. Within a minute of the restart, one welcome note in the tenant's planning channel; no "Unstick pull request" task for a pull request that was open before.
5. Queue one small task: it reaches a pull request whose CI reports. A pull request labelled `on-hold` never gets a health task, and an idle one gets a task only when its CI fails; the task text names the failing checks.
6. A docs-only task in a repository that lists a stack without its files: no tool of that stack runs (`check.stack_absent` in the job's events); a check that fails on the network shows `<tool>.environment` and the task stops for a person without a second Builder round.
7. On a sandbox repository whose Actions cannot start (a spending limit at 0, or Actions off): one task reaches checks, the owner gets one "CI did not start" card, the task stays in `checks` with no second Builder job; after the fix and a re-run it moves to `review`.
8. A pull request opened by a login that is neither the owner, an approver nor a bot gets no health task.

Where: outside
Status: pending
