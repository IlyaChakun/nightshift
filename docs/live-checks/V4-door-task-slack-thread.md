# A task added through the MCP door posts in the tenant's Slack channel

Plan item V4 of `docs/mvp/validation/`; design: `docs/design/02-control.md`, "Channels and messages" (one task, one thread in `#planning`).

Failed run, 2026-11-29 on `factory-stable-2026-11-28.9` (1e1e442), by the Mac thread's account, evidence `~/nightshift-evals/2026-11-29/` on the Mac, not read here: a task added with `task_add` of `nightshift mcp` on a Slack tenant sent its cards, a "Decision needed" card among them, to channel `inbox`; each outbox row failed with `slackapp: post: channel_not_found`. Fix: a door task on a chat app tenant starts with its `chat.channels.planning` channel (else `people.owner.chat`) and no message; the first card starts the thread there and `nightshift` records it on the task (`doors.IdeaThread`, `doors.AdoptThreads`).

Run on a real stack after an upgrade to the merge commit, on a Slack tenant with `chat.channels.planning` set:

1. Add a small idea with `task_add` through `nightshift mcp`.
2. Answer Lead's first card in its Slack thread, and let the task reach a "Decision needed" card.

Expected:

- Lead's first card is a new message in the planning channel; every later card of the task is a reply in that message's thread;
- the answer in the thread reaches the same task (`nightshift status --task <id>` shows `owner_message`), not a new task;
- `book.outbox` has no failed row for the task.

The tests `TestDoorIdeaOnAChatTenantPostsInItsPlanningChannel`, `TestIdeaThreadUsesTheTenantsChannel` and `TestAdoptThreadsRecordsTheFirstCardsThread` cover the logic on the chat twin.

Run 2026-12-04, read by the validation thread through the claude.ai door and the Slack connector (the stable tag was not read from there): step 1 passed. Task 1071 was added with `task_add` on the factory's own tenant at 10:58:48 UTC; Lead's spec card arrived as a new message with its three buttons in the tenant's planning channel at 11:00:22 UTC. The later cards of the task (the second spec card after Edit, "Approved. Builder starts now.", the status card and "Decision needed") are replies in that message's thread (read through the Slack connector, 13:05 UTC). `book.outbox` rows 691 to 698 of the task are all `sent` with no error on `factory-stable-2026-12-04.2` (160b376) (by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read). Not run: an owner's answer written in the thread; the task's decisions were made through the door.

Where: outside
Status: pending
