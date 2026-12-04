# A first deploy that waits reaches the owner, and its task reads as waiting

Plan: `docs/plan/environments/README.md`, item E7 (finding 1 of the Mac round on 2026-12-04, task #1077); source: design section 17, "Environments and promotion" (the first deploy to a new environment is a button). Runs on the owner's Mac.

1. On the sandbox tenant with `environments: [local auto, pilot button]` and no deployment on `local` yet, add a task from the terminal (`nightshift task add`), so it has no chat thread.
2. Let it merge.

Expect: `book.deployments` has no row for it, and a "Revision … waits for a decision before local" card with Promote and Hold reaches the owner's chat (planning channel, or the owner's chat), the web chat thread of the task and `inbox` of the MCP door. The log has no "has no chat thread" warning. The UI's task list puts the task under "Waiting for you" with the badge "merged, waits for local", the task page says "Merged, but not deployed to local yet", and `recent` of the MCP door gives `"waits": "local"`. After Promote, `local` runs the revision and the task reads "merged, waits for pilot" until pilot is promoted or held. Not proven on fakes: the real chat adapter adopting the new thread, the web chat screen.

Where: stack
Result so far: none

Status: pending
