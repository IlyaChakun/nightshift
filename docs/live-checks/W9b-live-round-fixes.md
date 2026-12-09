# Fixes of the live round of 2026-12-09

Plan: `docs/plan/ui/README.md` (the W9 round's findings) and `docs/plan/journeys/README.md`, item J14; source: findings 2, 3, 5, 6, 7 and 9 of the Mac round of 2026-12-09 (`docs/live-checks/W9-ui-validation-fixes.md`, `docs/live-checks/J14-interrupt-and-doctor.md`). Runs on the owner's Mac after a stable upgrade to a commit that holds them.

1. Open `http://127.0.0.1:3100/t/<tenant>` with no screen after the tenant.
2. Open the Overview of a tenant with an escalated task.
3. With two merged tasks that wait for one environment's Promote, open the Overview and the page of the earlier task.
4. Read the status message of a task that waits for Promote.
5. Run `deploy/upgrade.sh --check-only` and press Ctrl-C once `upgrade: journeys` prints.
6. When a task's `verify` fails with a long output, read the `verify.failed` finding.
7. Open the Overview of a tenant where one task waits for a spec approval and another for a review.

Expect: 1 shows the tenant's Overview. 2 says in words why the task stopped and what the owner decides, with no `decisions: [...]` text. 3 lists only the later task under "Waiting for you", and the earlier task's page says it goes with the revision of the later one. 4 names the zone after the time ("since 10:51 CET"). 5 ends with `interrupted during the journeys on <tenant>; nothing was tagged`, never "found defects", and `docker ps -a`, `docker network ls` and `docker compose ls -a` show nothing of the development stack or its previews. 6 names the failing test or package before the end of the output. 7 shows the spec card's text as the chat shows it, in paragraphs and a list with no literal `*` or `---`, and says of the review that its pull request, by number, waits for the owner's review, with no `lead.spec`, `handoff` or `task_created` text.

Not proven on fakes: real data of the tenants, a real Ctrl-C to the whole process group, a real failing `verify` in the worker.

Run 2026-12-09 on `factory-stable-2026-12-09.3` (a471d87) and `.4` (505fbae), by the Mac thread's result file (`live-round-2026-12-09-20261209T133744-6ca3.md` in the project files), read by the thread that records it; screenshots and raw output on the Mac, not read: steps 1 to 5 passed (3 on tasks 1077 and 1082, 4 on "since 14:36 CET", 5 on `.4`). Not run: step 6, no `verify` failed in the round. The cost label of the same round is closed: both APIs gave equal `estimated_usd` at one moment and `/` reads "Cost at API prices, 24 h". Found in step 2: a spec card showed the whole `lead.spec` payload and a review its `handoff` fields; step 7 checks the fix.

Run 2026-12-09 on `factory-stable-2026-12-09.5` (c64eddd), by the Mac thread's result file (`w9b-step7-2026-12-09.md` in the project files); page text captured on the Mac, not read: step 7 did not pass. The spec card showed its text, with the chat marks literal in one paragraph; the review showed `task_created` and the task's text, because the chat gets no status line for a review. Run step 7 again on a commit where the card renders chat text and a review names its pull request. Not run: step 6.

Run 2026-12-09 on `factory-stable-2026-12-09.6` (deb13b4), by the Mac thread's result file (`w9b-step7b-2026-12-09.md` in the project files); page text and screenshots on the Mac, not read: step 7 passed. The review read "Pull request #677 waits for your review on the code host.", the spec card showed no literal `*` or `---`. Seen there: `_italic_` and backticks stayed literal and nothing said that the spec goes on below the cut; the card now renders both and links the conversation (fixtures only). Not run: step 6, which keeps this check pending.

Where: stack
Status: pending
