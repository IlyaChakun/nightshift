# C13. Delegated spec approval per tenant

State: proposed

Source: owner, 2026-11-29 (Mac thread): a tenant in its MVP may run with review `off` (the second tenant did for a few hours that day); the spec card still waits for the owner's Approve, because no setting delegates it. Checked: `schemas/tenant.json` has no such field, and Lead's spec card always has Approve, Edit, Reject (`internal/control/dispatch/lead.go`).

What to do: `review.spec: owner | auto_low` in `tenant.yaml` (instance side, never in the repository: see C8). With `auto_low`, a spec whose blast radius is `low` is approved by the factory after the card has been shown for a quiet period, with the card saying so and Cancel still open; anything `medium` or higher waits for the owner. `team` keeps `owner`.

This lowers a human gate, so it needs the owner's explicit yes (AGENTS.md, "Ask before you do it"), and the default stays `owner`.

Check: T1 schema test; a T4 scenario where a `low` spec is approved after the period and a `high` one waits.
