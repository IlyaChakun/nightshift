# Builder on the factory's own repository gets its skills index

Source: the owner, 2026-12-04; `.nightshift/roles/builder.yaml`, `verifier.yaml` and `repo-skills.md` (design section 6, role briefs). Runs on the owner's Mac stable instance, on a tag that holds them, with the next task of the factory's own tenant.

1. Read the Builder job's prompt: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT payload->'instructions' FROM book.jobs WHERE role = 'builder' ORDER BY id DESC LIMIT 1"`.
2. `scripts/stable.sh compose logs nightshift | grep "role override skipped"`.
3. Read the job's transcript for a read of a file under `.agents/skills/`, when the task matches a line of the index.

Expect: step 1 lists `.nightshift/roles/repo-skills.md`, `internal/AGENTS.md` and `docs/AGENTS.md` beside `AGENTS.md`; step 2 prints nothing; step 3 shows the read. Not proven on fakes: that a real agent opens the skill the index names.

Run 2026-12-09 on `factory-stable-2026-12-09.2` (fe859be), by the Mac thread's result file (`live-round-2026-12-09.md` in the project files), read by the thread that records it; raw output in `~/nightshift-evals/2026-12-09/` on the Mac, not read (`D3-instructions.txt`): steps 1 and 2 passed (the Builder job's instructions list `AGENTS.md`, `.nightshift/roles/repo-skills.md`, `internal/AGENTS.md`, `docs/AGENTS.md`; "role override skipped" appears 0 times). Step 3 not shown: the task matched only the self-audit line, and the transcript has no read under `.agents/skills/`.

Where: model
Status: pending
