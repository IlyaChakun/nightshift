# Fixes of the live round of 2026-12-09

Plan: `docs/plan/ui/README.md` (the W9 round's findings) and `docs/plan/journeys/README.md`, item J14; source: findings 2, 3, 5, 6, 7 and 9 of the Mac round of 2026-12-09 (`docs/live-checks/W9-ui-validation-fixes.md`, `docs/live-checks/J14-interrupt-and-doctor.md`). Runs on the owner's Mac after a stable upgrade to a commit that holds them.

1. Open `http://127.0.0.1:3100/t/<tenant>` with no screen after the tenant.
2. Open the Overview of a tenant with an escalated task.
3. With two merged tasks that wait for one environment's Promote, open the Overview and the page of the earlier task.
4. Read the status message of a task that waits for Promote.
5. Run `deploy/upgrade.sh --check-only` and press Ctrl-C once `upgrade: journeys` prints.
6. When a task's `verify` fails with a long output, read the `verify.failed` finding.

Expect: 1 shows the tenant's Overview. 2 says in words why the task stopped and what the owner decides, with no `decisions: [...]` text. 3 lists only the later task under "Waiting for you", and the earlier task's page says it goes with the revision of the later one. 4 names the zone after the time ("since 10:51 CET"). 5 ends with `interrupted during the journeys on <tenant>; nothing was tagged`, never "found defects", and `docker ps -a`, `docker network ls` and `docker compose ls -a` show nothing of the development stack or its previews. 6 names the failing test or package before the end of the output.

Not proven on fakes: real data of the tenants, a real Ctrl-C to the whole process group, a real failing `verify` in the worker.

Open from the same round: `/` labelled the cost "Cost, 24 h" while the tenant's Overview said "cost at API prices"; both read one value in the code, so read `/api/v1/overview` and `/api/v1/tenants/<tenant>/overview` at the same moment and compare `estimated_usd`.

Where: stack
Status: pending
