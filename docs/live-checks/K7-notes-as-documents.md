# An agent's note is found as unverified, and never in a prompt

Plan: `docs/plan/knowledge/README.md`, item K7; design section 13. Runs on the owner's Mac stable instance, on a tag that holds K4 and K7.

1. After the upgrade, count the copied notes: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT (SELECT count(*) FROM book.notes) AS notes, (SELECT count(*) FROM book.documents WHERE kind = 'note') AS documents"`.
2. Take the words of a Builder note from `book.notes` and ask the claude.ai connector's `search` for them.
3. Send `/ns search <the same words>` in the tenant's chat.
4. Read the next Builder job's prompt (as in `K5-earlier-work-in-prompts.md`).

Expect: step 1 shows equal counts; step 2 lists the note with `unverified: true`; step 3 shows it with `(unverified)`; step 4 holds no note text. Not proven on fakes: notes written by real agents, and their text through the masker.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: step 1 passed, 107 notes and 107 `note` documents. Every `note` document is `proposed`, and no note has been approved yet. Not run: steps 2 to 4.

Where: outside
Status: pending
