# A Lead basis names only files that exist

Plan: `docs/plan/mvp-followups/N22-basis-names-real-files.md`. Runs on the owner's Mac stable instance, on a tag that holds N22, in the sandbox channel.

1. Ask Lead a question about a file that is not in the project ("What does docs/runbook.md say about restores?" in a project without it).
2. Read the task with `nightshift status --task <id>` and the worker log of the Lead jobs.
3. Ask an ordinary planning question and read the card.

Expect: for step 1 either one `lead.rejected` with "these paths are not in the repository" and a corrected answer that says it could not open the file, or an answer with the line "Not found in the repository: …" after a second miss; the log line "basis paths checked" shows `missing` greater than 0. For step 3 the card has no "Not found" line and the log shows `missing=0`. Not proven on fakes: whether a real Lead names a path with a section or a line suffix in a form the check cannot read, and how often a real Lead names a file it did not open.

Run 2026-12-03, by the Mac thread's account on `factory-stable-2026-12-03` (02b6283), not read from here (no evidence path reported): step 1 had no send-back, and the worker log had no "basis paths checked" line, so the expectation could not be read; cause: the check logged nothing when a reply named no repository path; fix: the PR after this record.

Where: model
Status: pending
