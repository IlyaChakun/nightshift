# Builder's prompt names an earlier task of the tenant

Plan: `docs/plan/knowledge/README.md`, item K5; design section 13. Runs on the owner's Mac stable instance, on a tag that holds K3 and K5, after the outcome sweep has written the outcomes of earlier tasks (live check K3).

1. Pick a market-brain step whose goal shares words with an ended task (for example a follow-up of task 1037) and let it reach `building`.
2. Read what the jobs got: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT task_id, payload FROM book.events WHERE kind = 'context.earlier' ORDER BY id DESC LIMIT 5"`.
3. Read the Builder job's prompt: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT payload->>'prompt' FROM book.jobs WHERE role = 'builder' ORDER BY id DESC LIMIT 1"` and find the part "Earlier work in this project".

Expect: step 2 shows a `builder` and later a `verifier` row naming `task:<id>` of the earlier task; step 3 shows that task's outcome line, at most 150 words in the part. Not proven on fakes: whether real goals find the right outcomes, and whether Builder uses them.

Where: model
Status: pending
