# C15. A work instance runs on an organization's API key

Plan item: [C15a](../plan/tenants/C15-work-instance.md). Source: this PR.

- Run: on a machine with a second checkout, `nightshift setup --trust-domain work --repo <org>/<repo> --tenant example-team`, put the organization's key into `deploy/secrets/harness/ANTHROPIC_API_KEY`, start it with its own compose project name, `nightshift doctor --worker`, then one small task. Then change a provider to `auth: subscription` and run `nightshift config validate`.
- Expect: the task reaches a pull request with Builder jobs on `claude-api` (`book.jobs.provider`); the worker's job env holds no `CLAUDE_CODE_OAUTH_TOKEN`; validate refuses the subscription provider with "personal plan".

Needs an organization's API key, which only its owner can give.

Where: outside
Status: pending
