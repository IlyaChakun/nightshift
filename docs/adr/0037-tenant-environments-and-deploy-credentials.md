---
status: accepted
date: 2026-12-04
---

# Tenant environments, promotion and deploy credentials

## Context and Problem Statement

The factory knows one production target per project (ADR 0014). The owner wants it to own the path from merge to deploy for every tenant: one project deploys only locally, another goes through `local`, `dev`, `pilot` and `prod`; deploys cost no model tokens, an agent designs the deploy once and returns only when one fails, and production keeps a person's button. A remote environment needs a credential and a host. Where do those live, who may use them, and how does a deploy stay code while agents write the recipe?

## Considered Options

- Named environments in the tenant layer, deploys as code in a deploy job that alone reads one environment's credentials; credential paths in a fixed order of preference (none, delegated, factory-held files).
- Hand every deploy to the tenant's CI: the factory only merges, the code host's environments hold secrets and approvals.
- A secret store service inside the instance (Vault or OpenBao) that issues short-lived credentials to deploy jobs.
- Give the Builder agent a deploy tool and the credentials for the task.

## Decision Outcome

Chosen option: "Named environments in the tenant layer, deploys as code in a deploy job", because it extends what is built (the `Deployer` interface, the deployer service, the step journal, the button) and keeps the three existing rules: side effects are code, the worker holds no credential, and irreversible steps wait for a person.

- **Two layers.** `tenant.yaml` (the instance owner) lists environments: name, order, `promote: auto | button`, `production`, the secret names and the exact hosts each may use. `project.yaml` (the repository) gives each a deploy target. A project cannot add an environment, a secret name or a host, or turn a button into `auto`.
- **Promotion.** A deployment is a revision of `main` on one environment, journaled in the book. After the merge the conductor deploys along the `auto` environments in order, with smoke after each, and stops at a `button` environment with a card bound to revision and environment. `production: true` is always `button`; the first deploy to a new environment is too.
- **Agents.** A deploy runs no model. An agent writes the deploy strategy when an environment is added (a normal task through the gates; deploy recipes are blast radius `critical`) and gets a task with the masked log when a deploy fails.
- **Credentials, in order of preference.** None (`compose-local`, or a target that pulls from git). Delegated (the tenant's CI or GitOps agent holds them; the factory starts the run and reads the result). Factory-held (one file per secret per environment on the instance). Only a one-off deploy job reads factory-held files, with one environment's directory mounted and a network path to that environment's hosts only.
- **Later, behind the same small `SecretSource` interface:** an external store or short-lived credentials, with the first tenant that needs them.
- Each secret and each host is still the owner's decision (`AGENTS.md`, "Ask before you do it"). The first stage enables only a local environment and needs neither.

### Consequences

- Good: a tenant grows from one environment to four by editing two files; the core sees environments, not platforms.
- Good: a compromised agent or worker reaches no deploy credential; a compromised recipe reaches one environment's hosts only.
- Good: every deploy, its revision, decision and secret names are in the book, so the UI can show what runs where.
- Bad: factory-held files are long-lived secrets on the instance. Mitigation: one credential per environment with the least rights at the target, rotation warnings, the delegated path first where the target has one.
- Bad: one more egress list (deploy) and a one-off job to build before the first remote environment.
- Bad: the recipe is written by an agent and runs beside the credential. Mitigation: read from `main` only, owner review of deploy paths, declarative adapters where the recipe is data, masked output, the per-environment host list.

## Pros and Cons of the Options

### Hand every deploy to the tenant's CI

- Good: the factory holds no deploy secret; the code host has environments, required reviewers and OIDC to clouds ([GitHub docs](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments), read 2026-12-04).
- Bad: nothing for a project that deploys on a laptop or has no CI deploy; the factory cannot order promotions, roll back or show state without reading another system; required reviewers on private repositories depend on the plan. Kept as the delegated path, not as the only one.

### A secret store service in the instance

- Good: leases, revocation and dynamic credentials ([Vault leases](https://developer.hashicorp.com/vault/docs/concepts/lease), read 2026-12-04).
- Bad: one more service to run, unseal and back up, against ground rule 2, for a factory whose first stage needs no secret. Vault is under BSL; OpenBao is the MPL fork (by press reports, licence file not opened). Left as a later `SecretSource`.

### A deploy tool for the Builder agent

- Good: the agent adapts to any platform.
- Bad: every deploy costs tokens, the credential enters a context that reads foreign text, and the button no longer gates code. Rejected: it breaks ground rule 5 and design section 16.

## More

Comparison with GitHub environments, OIDC, Vault, SOPS, Argo CD and Flux: `docs/research/deploy-credentials.md`. Design: section 17, "Environments and promotion" and "Deploy credentials". Plan: `docs/plan/environments/README.md`.
