# A failed deploy opens a task that carries its log

Plan: `docs/plan/environments/README.md`, item E4; source: the owner, 2026-12-04 (ADR 0037). Runs on the owner's Mac after E3b's check.

1. On the tenant of E3b's check (`local` auto, `pilot` button), merge a task whose change makes the entry service's healthcheck fail only on `pilot`, for example through an environment variable that only `pilot`'s recipe sets; or stop the deployer between Promote and the release three times for the platform case.
2. Press Promote on the card.

Expect: `pilot` is rolled back (`docker compose ls` shows the earlier revision), the thread says it failed and was rolled back, and a new task "Fix the failed deploy of revision … to pilot" is queued whose text holds the deploy output under "From the deploy output:" with no secret and no color codes (`nightshift status --task <id>`). The next merge waits on a card before `pilot`. Not proven on fakes: the real deployer's error text, masking of a real secret shape in it, and Lead's handling of the task.

Where: stack
Result so far: none

Status: pending
