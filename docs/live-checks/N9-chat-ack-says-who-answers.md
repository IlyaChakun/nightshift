# No text ack while Lead talks

Plan: `docs/plan/mvp-followups/README.md`, item N9; source: a live task of 2026-11-29, where the owner's questions got "Учёл в задаче" twice and Lead's real answers came 70–95 s later; the owner then asked for the 👀 reaction alone. Runs on the owner's Mac stable instance, on a tag that holds N9, in a Slack tenant's channel.

1. Start a task in Slack. When Lead asks its first question, reply in the thread with a question of your own.
2. Your message gets 👀 at once and no text from the bot; Lead's answer follows in the same thread.
3. Write a second message while Lead's job is still open: again only 👀, and Lead's next reply answers it.
4. On a spec card, write a message without pressing a button: the bot asks you to press Edit.

Expect: no bot text in a Lead thread stands in for Lead's answer. A tenant without a Lead role or provider gets a card that says so, and the task is canceled (J4). Not proven on fakes: Slack showing the reaction, and the wait between the reaction and Lead's answer.

Run on tag .5: Not run on 2026-11-29 on `factory-stable-2026-11-29.5` (7acf2e5), by the Mac thread's account, raw results `~/nightshift-evals/2026-11-29/live-checks-29.5.txt` (not read from here).

Where: outside
Status: pending
