# Chat with Lead in the web UI

On the Mac, with the `ui` profile running a tag that holds W11a and W11b, and `web: { write: true }` in the sandbox tenant's `tenant.yaml`:

1. Open `http://127.0.0.1:3100/t/<sandbox tenant>/chat`. The channel lists the tenant's tasks, newest message first; a task whose card waits says "waits for you".
2. Open one real task that went through Slack. Its thread shows the owner's words and the same cards, in the same order, as its Slack thread; a link opens in a new tab.
3. Type a small task in "New task for Lead" and send it. The page asks once for the door token (`sudo cat deploy/secrets/ui_door_token`), then opens the new task's thread; within a few seconds Lead's first card appears there and in Slack.
4. Reply to Lead's question in the thread. The reply shows "via web" and Lead answers.
5. Reply on a released task: the page shows the door's reason and keeps the text.
6. From another site, `curl -X POST -H 'Origin: https://example.com' -H 'Content-Type: application/json' http://127.0.0.1:3100/door/v1/session -d '{}'` answers 403; with `-H 'Host: evil.test'` and no Origin, 403.

The read routes, the door's guards and the screen are tested on fakes, Postgres and fixtures (`internal/experience/readapi`, `internal/experience/webdoor`, `ui/e2e/chat.spec.ts`). A real browser against a running stack, with real Slack cards, is not.

Where: stack
Status: pending
