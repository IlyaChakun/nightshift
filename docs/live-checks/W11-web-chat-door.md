# Chat with Lead in the web UI

On the Mac, with the `ui` profile running a tag that holds W11a to W11e, and `web: { write: true }` in the sandbox tenant's `tenant.yaml`:

1. Open `http://127.0.0.1:3100/t/<sandbox tenant>/chat`. The channel lists the tenant's tasks, newest message first; a task whose card waits says "waits for you".
2. Open one real task that went through Slack. Its thread shows the owner's words and the same cards, in the same order, as its Slack thread; a link opens in a new tab.
3. Type a small task in "New task for Lead" and send it. The page asks for no sign-in and opens the new task's thread; within a few seconds Lead's first card appears there and in Slack.
4. Reply to Lead's question in the thread. The reply shows "via web" and Lead answers.
5. Reply on a released task: the page shows the door's reason and keeps the text.
6. On a spec card press Edit with a note: Lead redrafts; on the new card press Approve: the task goes to Builder, and the Slack card shows the choice. Press a button on a card the page shows as replaced (open the thread in two tabs, decide in one): the other says "read the inbox again".
7. After a merge, a promotion card for a `button` environment shows Promote and Hold; Hold keeps the environment, Promote deploys on the next pass. A `production: true` environment's card shows no buttons and says it is promoted only from chat.
8. The sandbox tenant with `chat: { adapter: inbox }`: the next morning digest appears once under "From Nightshift" in the channel; "Notify me when a card waits", then a new card shows a browser notification while the tab is open.
9. From another site, `curl -X POST -H 'Origin: https://example.com' -H 'Content-Type: application/json' http://127.0.0.1:3100/door/v1/tenants/example-solo/tasks -d '{}'` answers 403; with `-H 'Host: evil.test'`, nginx answers 421.
10. A merged task whose revision waits for Promote: the task page reads "Now: merged, waits for Promote before `local`", its status message ends with "Waits for a person's Promote before `local`" (and at "✓ Merged" again after Promote), and the chat footer says it waits for Promote or Hold, not that it is finished.

The read routes, the door's guards and the screen are tested on fakes, Postgres and fixtures (`internal/experience/readapi`, `internal/experience/webdoor`, `ui/e2e/chat.spec.ts`). A real browser against a running stack, with real Slack cards, is not.

Run 2026-12-09 on `factory-stable-2026-12-09.2` (fe859be), by the Mac thread's result file (`live-round-2026-12-09.md` in the project files), read by the thread that records it; raw output in `~/nightshift-evals/2026-12-09/` on the Mac, not read (`W11-guards.txt`, `shots/`): passed for the guards (cross-site session and task 403, a foreign host name 421, `POST` to the read API 405), step 1 (channel, newest first), step 3 (a new task from the page, no sign-in; Lead's spec card came about 3 minutes later, behind Builder jobs on the one stable worker) and step 10 (merged, waits for Promote). Step 11 differs: a released task's thread has no reply box. Not run: steps 4 and 6 to 9, which wait for the owner's clicks on task 1081, and step 12.

Where: stack
Status: pending
