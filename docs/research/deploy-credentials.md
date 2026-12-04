# Deploy credentials and environments: what others do

> Read on 2026-12-04 for ADR 0037. Verdict: no system fits as a whole. We take the environment with its own secrets and approval from GitHub, the pull model from GitOps as the preferred path, and leave secret stores and OIDC issuing for later. Nothing here was run; every fact is from the linked page or a search summary of it.

## The question

A tenant deploys to several environments. Where does the credential for each live, who can use it, and how does production keep a person in the loop, while the deploy itself runs as code?

## Systems

| System | What it does | We take | We do not take |
|---|---|---|---|
| GitHub environments | A job that names an environment gets that environment's secrets only, and only after up to six required reviewers (one is enough) approve; unapproved jobs fail after 30 days; self-approval can be blocked ([docs](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments)) | The shape: secrets belong to an environment, and the approval releases them. The delegated path can use it as a second gate | As the only path. Availability of required reviewers on private repositories depends on the plan (the docs pages disagree, so check per repository) |
| GitHub OIDC | A workflow asks the cloud for a short-lived token; the cloud checks the `sub` claim, which for an environment job is `repo:<owner>/<repo>:environment:<name>` ([docs](https://docs.github.com/en/actions/reference/security/oidc)) | The idea of binding a credential to an environment name. Works today inside the delegated path | The factory as its own OIDC issuer: it needs a public URL for keys and a trust setup per cloud. Later |
| Workflow dispatch | An App starts a workflow through the API with the "Actions" repository permission at write ([docs](https://docs.github.com/en/rest/actions/workflows)) | The delegated adapter would use it | The factory's App has no such permission today; adding it is the owner's call |
| Vault, OpenBao | Dynamic secrets with a lease; revoking the lease deletes the credential at the target ([docs](https://developer.hashicorp.com/vault/docs/concepts/lease)). OpenBao is the MPL-2.0 fork made after Vault moved to BSL (press reports; licence files not opened) | Leases and revocation as the target for a later `SecretSource` | A service to run, unseal and back up now |
| SOPS with age | Secrets encrypted in git; the private key stays where they are decrypted ([Flux guide](https://fluxcd.io/flux/guides/mozilla-sops/)) | Nothing now | It moves the long-lived secret to one key file and adds a tool; a file per secret on the instance is simpler for a first remote environment |
| Flux | Agents in the cluster pull the desired state from a source and reconcile on an interval; sources are read-only to the cluster ([concepts](https://fluxcd.io/flux/concepts/)) | The pull model as the first preference: release is a merge and a tag, the factory holds no cluster credential | Running it for a tenant: the tenant brings it |
| Argo CD | Sync windows allow or deny syncs in a time window, with an override for manual syncs ([docs](https://argo-cd.readthedocs.io/en/stable/user-guide/sync_windows/)) | Confirms the release window plus a manual button we already have (design section 17) | Same as Flux |

## What follows for the design

1. Credentials belong to one environment and are released by that environment's approval.
2. Prefer a target that needs no credential in the factory (local engine, pull from git), then one where the tenant's CI holds it, then files on the instance.
3. The deploy runs as code with one environment's credentials and hosts; agents never hold either.
4. Keep the secret source behind a small interface, so a store or short-lived credentials can replace files without touching the conductor.

## Not checked

- The plan limits of GitHub environments for private repositories on the owner's account.
- OpenBao's licence file and current release; Vault's licence text.
- SOPS's own documentation (only the Flux guide was read).
- Whether a tenant's existing CI could deploy for it: no tenant repository was read.
