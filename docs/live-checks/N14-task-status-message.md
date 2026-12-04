# The task thread shows one status message

Plan: `docs/plan/mvp-followups/README.md`, item N14; source: the owner's report of 2026-11-29 that after Approve a tenant task showed nothing in its Slack thread for 20 minutes. Runs on the owner's Mac stable instance, on a tag that holds N14.

1. In the sandbox channel, bring a small task to spec Approve.
2. Within a tick the thread gets one "Статус задачи #N" (or "Status of task #N") message: ✓ for steps done, ✱ with "since HH:MM" in the tenant's time zone for the current step, ○ for the rest.
3. Watch the task to the merge: the same message changes in place (no new posts for each step) and ends with every step ✓, "Merged".
4. Make a task escalate (for example cancel its Builder job): the same status message shows "⏸ Ждёт вашего решения" at the step it stopped; press Continue and it shows "✱" for that step again with the new time. On another escalated task press Revisit: the message ends at "↩ Спека снова у Lead"; press Cancel on a third: it ends at "✕ Отменена".
5. On another task, stop the worker while Builder runs and wait 45 minutes: the thread gets one note that the task has not moved, and only one.

Expect: steps 2 to 5 as written; a task that escalates gets the "Decision needed" card and no stall note (regression of 2026-11-29 on tag .5); a task merged without a person's review shows no "Ждёт Approve человека" step at the end; the answer to a click on a task made through a door goes under the clicked card; after a restart of `nightshift` a task gets a new status message (the slot is kept in memory). Not proven on fakes: Slack's `chat.update` on the status message and how the lines render.

Run on tag .5: The status message (steps 2 and 3) passed 2026-11-29 on `factory-stable-2026-11-29.5` (7acf2e5), by the Mac thread's account, raw results `~/nightshift-evals/2026-11-29/live-checks-29.5.txt` (not read from here). Not run: the stall note. Found: the final status ticks "Ждёт Approve человека" when no approval was asked (fix in the thread that owns the status message).

Where: outside
Status: pending
