# A promotion waits on a card and a person's Promote releases it

Plan: `docs/plan/environments/README.md`, item E3b; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac.

1. On a tenant whose project releases with `compose-local`, list two environments in its `tenant.yaml`: `[{ name: local, promote: auto }, { name: pilot, promote: button }]`, give `pilot` the same `compose-local` target as `local` under `environments` in `.nightshift/project.yaml`, and restart the stable instance.
2. Merge one task. Expect a "Revision … waits for a decision before pilot" card in the task's thread with Promote and Hold.
3. Press Promote.

Expect: `ns-<tenant>-env-pilot` runs the merge commit (`docker compose ls`), `book.deployments` has a `pilot` row with `decision` `button:<your chat id>`, the thread says "Promoted", and the card shows the choice. A second merge before the click replaces the card (the old one's click changes nothing) and names both tasks. Not proven on fakes: the real chat buttons, the deployer service and the tenant loop waking on the click.

Where: stack
Result so far: none

Status: pending
