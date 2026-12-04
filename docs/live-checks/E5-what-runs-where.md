# The web UI shows what runs where

Plan: `docs/plan/environments/README.md`, item E5; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac after E3b's check, with the UI profile up (`docker compose --profile ui up -d`).

1. Open `http://127.0.0.1:<ui port>/t/<tenant>/environments` for the tenant of E3b's check.
2. Compare each row with the book: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT environment, revision, previous, decision, result FROM book.deployments WHERE tenant = '<tenant>' ORDER BY id DESC"` and `... -c "SELECT environment, revision, state FROM book.promotions WHERE tenant = '<tenant>' AND state IN ('waiting', 'held', 'promote')"`.

Expect: each environment in `tenant.yaml` order; "Runs" is the revision of the latest deployment there, or the `previous` it was rolled back to, with its task; "Promoted by" is "a person" for a button press and never a chat id; "Last smoke" says "failed, rolled back" after E4's broken deploy; a revision waiting on a card shows under "Waiting for a person" with "waits", or "held" after Hold; no Promote or Hold button. Not proven on fixtures: the views under the real `readapi_ro` login on the stack, and the real tenant's environment names.

Where: stack
Result so far: none

Status: pending
