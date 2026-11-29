# C4. Self-service onboarding from the App installation

State: proposed

Source: owner, 2026-11-29: can another person connect a project without the owner. Before the first tenant of another person, with M3b, M3c and M3e.

Today a person runs `tenant init --discover`, the `onboard-tenant` skill and `tenant init --open-pr` by hand. The factory has no webhook and reads no installation event: its App is made with the webhook off (`docs/setup.md` section 5, `internal/adapters/github/manifest.go`). Someone running their own instance already creates their App with the manifest flow (`nightshift setup github-app`).

What to do: a public install link of the App; on the installation event (a webhook, or a poll of the App's installations) the factory starts discovery, asks the `onboard-tenant` questions in the new tenant's door and opens the `.nightshift/` pull request. Needs an owner decision: a public webhook endpoint or a new egress or ingress host, and the data class of another person's repository.

Check: a T4 scenario on the GitHub twin, from an installation to the onboarding pull request; a live check with a second account.
