# Status

> Phases 0–4 are built; phase 5 (Lead) meets its Done criterion on fakes and local Postgres, and its supervisor, timeline and model pins ran live. Phase 6 met its Done criterion: the MVP validation passed on the owner's Mac on 2026-11-29 (V0 to V6, `docs/plan/mvp-validation/README.md`); its leftovers (P3, P6e, a preview back on demand) are in `docs/plan/phase-6/README.md`. What still owes a live check: `docs/plan/live-checks.md`. Next: prove the core loop on the first real tenant, market-brain; until it merges a product step through the factory, new work is limited by `docs/plan/focus.md`.

Rewrite only when something true across phases changes. Limit: 40 lines and 600 words (skill `write-docs`). No history. Updated: 2026-12-02.

Each phase's last done, next step and open work are in the "Status" block at the top of its `README.md` under `docs/plan/` (index: `docs/plan.md`). Update yours there, not here: this file is shared by every thread.

## Across phases

- Live: `make drill` passed on the owner's Mac (22 of 22, 2026-11-25: restore, restart, no token, no egress); one chat idea reached `released` on the `nightshift` tenant (#148); `claude-sub` and `codex-api` Builder jobs produced patches that passed `verify`.
- market-brain (a real tenant, Slack and the MCP door): four docs-only tasks released by 2026-12-02; its first code step (task 1038) stopped on the toolchain and protected-path bootstrap of a new repository, which phase 5 handles.
- Merged work that still owes a check on a real stack is queued in `docs/plan/live-checks.md`, with what to run and the result of each check.

## Blockers

- Revoke the Slack config token that was shown in chat.
- `make verify` on an arm64 Mac: `gitleaks dir` scans the ignored `.env`. The pinned `hadolint` (x86_64 only) crashes there; `make docker-lint` falls back to the official image (passed live 2026-11-28, `docs/plan/live-checks.md`).

## Questions for the owner

All of them are in `docs/decisions.md`; this file keeps no list of its own.
