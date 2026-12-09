# C15. A work instance from the same code

State: open

Source: owner, 2026-12-02 (project thread "Make the factory usable as a generic harness"): remove what ties the factory to one person, so it can run as a self-hosted harness for a company's project on a company credential. The design already separates personal and work instances (design sections 12 and 17); the config did not enforce it, and `nightshift setup` could only write a personal instance.

- [ ] C15a. `feat(config): a work instance refuses personal plans; setup --trust-domain` — the config refuses `auth: subscription` and `auth: chatgpt` on `trust_domain: work`, and a claude provider whose `key_env` is not `ANTHROPIC_API_KEY`; the claude adapter runs `org_api_key` bare like `api_key`, and the worker refuses an auth it does not know; `nightshift setup --trust-domain work` names the instance and defaults Builder to `claude-api`; `docs/setup.md`, "A work instance"; T1. Built; [live check pending](../../live-checks/C15-work-instance.md).
- [x] C15b. `docs(design): neutral wording for any operator` — the design names a personal instance and its operator, not one person, and states the work-instance refusal (sections 0, 3, 12, 18).

Check: `go test ./internal/customization/config/ ./internal/execution/harness/claude/ ./cmd/nightshift -run 'TestSetup|TestClaudeAuth'`; live: the C15 check.
