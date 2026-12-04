# Lead answers first and shows the plan taking shape

Plan: `docs/plan/mvp-followups/README.md`, item N10; source: the owner's dialog of 2026-11-29 in a Slack tenant, where Lead's turns had no structure and a question got a new question back. Runs on the owner's Mac stable instance, on a tag that holds N10.

1. Start a planning task in Slack. After Lead's first question, reply with a constraint and two questions of your own.
2. Lead's next card answers both questions in its text before its own question, and shows a "Черновик" (or "Draft so far") block with lines that start with decided, proposed or open.
3. Answer two more turns: the draft grows and keeps what was decided.
4. When the spec card comes, it is one Slack message: the text, a divider, then the title, "Критерии приёмки" with one criterion per line, "Вне задачи" as a list, and the basis line.

Expect: no criterion runs into the next one, and no owner question is left unanswered. Not proven on fakes: how a real Lead uses `draft`, whether answers to several questions fit the 60-word `text` without send-backs, and how Slack renders `*bold*`, bullets and the divider.

Run on tag .5: Steps 1, 2 and 4 passed 2026-11-29 on `factory-stable-2026-11-29.5` (7acf2e5), by the Mac thread's account, raw results `~/nightshift-evals/2026-11-29/live-checks-29.5.txt` (not read from here). Not run: step 3.

Where: outside
Status: pending
