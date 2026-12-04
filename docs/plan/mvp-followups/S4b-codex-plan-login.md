# Run codex-sub on a Plus or Pro plan with its own login

State: proposed

Source: S4, design section 12, owner decision of 2026-11-26 in `docs/decisions.md` (personal instance on the owner's ChatGPT plan, egress `chatgpt.com` and `auth.openai.com`).

## Problem

`codex-sub` (S4) reads a Codex access token from `CODEX_ACCESS_TOKEN`. Only ChatGPT Business and Enterprise workspaces can create one ([Access tokens](https://learn.chatgpt.com/docs/enterprise/access-tokens), seen 2026-11-29 in a search excerpt). A Plus or Pro plan has no such token, so S4 cannot run there. Claude has `claude setup-token` (a one-year token, Pro and up, [authentication](https://code.claude.com/docs/en/authentication), read 2026-11-29); Codex has no equivalent for personal plans.

## What OpenAI supports instead

A ChatGPT login kept in `auth.json`: `codex login --device-auth` on a headless machine, then Codex refreshes the tokens and writes the file back. The CI guide says to persist the refreshed file and to let one machine or one serialized job stream use each copy ([Maintain Codex account auth in CI/CD](https://developers.openai.com/codex/auth/ci-cd-auth), seen 2026-11-29 in a search excerpt, page not opened: the cloud proxy blocks the host).

In codex-cli (`codex-rs/login/src/auth/manager.rs`, main of 2026-11-29) a refresh token is single-use: a second user of the same copy fails with "refresh token was already used". So:

- copying the Mac's `~/.codex/auth.json` into the worker logs one side out; not allowed;
- a read-only mount fails at the first refresh;
- a separate login for the factory works: its own refresh chain, the Mac stays signed in.

## Item

- Auth mode `chatgpt-login` for `codex-sub`: `CODEX_HOME` on a named volume writable only by the agent user, holding the factory's own `auth.json`; one session at a time (already the rule for `codex-sub`).
- `nightshift` subcommand or runbook step that runs `codex login --device-auth` once in the worker; the owner approves the device code in the browser.
- `nightshift check` reports the login state without printing a token; a refresh failure stops the job with a clear reason, never falls back to an API key.
- Tests: T1 on the adapter's arguments and environment; T6 that the volume is not readable by other services.

## Open before building

- The owner's plan (Plus, Pro or Business) is not checked here; on Business the existing S4 path works and this item is not needed.
- The agent in the worker can read `auth.json`, as it can read the env token today; the isolation stays as in S4.
- Read the CI guide and ChatGPT terms in full on the Mac before building (this thread could reach them only through search excerpts).
