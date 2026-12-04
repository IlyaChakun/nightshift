# Status

> The MVP (phases 0–6) closed on 2026-12-04: `docs/mvp/README.md` says what was built and checked live. Its open items, mostly live checks of built work, are in `docs/plan/mvp-followups/README.md`; what still owes a live check is in `docs/plan/live-checks.md`. market-brain, the first real tenant, has released product code through the factory since 2026-12-02. Current phase: 7; the factory develops itself through its stable instance.

Rewrite only when something true across phases changes. Limit: 40 lines and 600 words (skill `write-docs`). No history. Updated: 2026-12-04.

Each phase's last done, next step and open work are in the "Status" block at the top of its `README.md` under `docs/plan/` (index: `docs/plan.md`). Update yours there, not here: this file is shared by every thread.

## Across phases

- Live: `make drill` passed on the owner's Mac (22 of 22, 2026-11-25: restore, restart, no token, no egress); one chat idea reached `released` on the `nightshift` tenant (#148); `claude-sub` and `codex-api` Builder jobs produced patches that passed `verify`.
- market-brain (a real tenant, Slack and the MCP door): product code released through the factory from task 1038 (2026-12-02) on; the plan freeze of 2026-12-02 ended with it.
- Merged work that still owes a check on a real stack is queued in `docs/plan/live-checks.md`, with what to run and the result of each check.

## Blockers

- Revoke the Slack config token that was shown in chat.
- `make verify` on an arm64 Mac: `gitleaks dir` scans the ignored `.env`. The pinned `hadolint` (x86_64 only) crashes there; `make docker-lint` falls back to the official image (passed live 2026-11-28, `docs/plan/live-checks.md`).

## Questions for the owner

All of them are in `docs/decisions.md`; this file keeps no list of its own.
