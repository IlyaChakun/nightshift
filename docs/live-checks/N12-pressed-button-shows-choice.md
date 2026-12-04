# A pressed chat button shows the choice

Plan: `docs/plan/mvp-followups/README.md`, item N12; source: the owner's report of 2026-11-29 that pressing a Slack button changed nothing on the card. Runs on the owner's Mac stable instance, on a tag that holds N12.

1. In the sandbox channel, bring a task to a spec card and press Edit (or any button of a card).
2. Within a few seconds the same card loses its buttons and ends with the line "✅ Выбрано: *Edit* — @you" (or "Chosen"); the reply follows in the thread as before.
3. Restart `nightshift`, then press a button on a card posted before the restart.

Expect: step 2 as written; in step 3 the reply comes, and the card keeps its buttons (the click is kept only in memory). Not proven on fakes: that Slack accepts `chat.update` with the click's own blocks, and how the context line renders.

Run on tag .5: Not run on 2026-11-29 on `factory-stable-2026-11-29.5` (7acf2e5), by the Mac thread's account, raw results `~/nightshift-evals/2026-11-29/live-checks-29.5.txt` (not read from here).

Where: outside
Status: pending
