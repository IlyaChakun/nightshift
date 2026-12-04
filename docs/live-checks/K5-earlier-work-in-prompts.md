# Builder's prompt names an earlier task of the tenant

Plan: `docs/plan/knowledge/README.md`, item K5; design section 13. Runs on the owner's Mac stable instance, on a tag that holds K3 and K5, after the outcome sweep has written the outcomes of earlier tasks (live check K3).

1. Pick a market-brain step whose goal shares words with an ended task (for example a follow-up of task 1037) and let it reach `building`.
2. Read what the jobs got: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT task_id, payload FROM book.events WHERE kind = 'context.earlier' ORDER BY id DESC LIMIT 5"`.
3. Read the Builder job's prompt: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT payload->>'prompt' FROM book.jobs WHERE role = 'builder' ORDER BY id DESC LIMIT 1"` and find the part "Earlier work in this project".

Expect: step 2 shows a `builder` and later a `verifier` row naming `task:<id>` of the earlier task; step 3 shows that task's outcome line, at most 150 words in the part. Not proven on fakes: whether real goals find the right outcomes, and whether Builder uses them.

Run 2026-12-04, read by the validation thread from a claude.ai project through the connectors `Nightshift` and `Nightshift market-brain` (the stable tag was not read from there): step 2 seen in the timeline of market-brain task 1070 (2026-12-04, 01:50 to 02:35 UTC): `context.earlier` entries for its Builder jobs 337, 338 and 340 and its Verifier jobs 339 and 341 name `task:1068`, `task:1066` and others. Not run: step 3 (the prompt part and its length), and whether Builder used them.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: step 3 read on Builder job 346 of task 1071. The part is there with 150 words and two entries (`task:1000`, `task:1004`), but each entry repeats the request three times and is cut before the reason the task ended ("Result: escalated (budget_e"), so it did not say that task 1000 stopped on the same failing verify; `task:1001` is in the `context.earlier` event and not in the prompt.

Where: model
Status: failed 2026-12-04, the run above, fix: plan item K11a (`docs/plan/knowledge/K11-memory-fixes.md`)
