# A spec sent back always comes back as a card

Plan: [`N23-spec-card-after-edit.md`](../plan/phase-5/N23-spec-card-after-edit.md). Runs on the owner's Mac stable instance, on a tag that holds N23.

1. Run the journey `owner-question` at the next upgrade: a spec card, then Edit with a question about the spec.
2. Read the task with `nightshift status --task <id>` and the worker log of its Lead jobs.

Expect: after the Edit the thread gets a spec card with Approve, Edit and Reject again, either Lead's new spec or the earlier one with the line "Lead sent no new spec", and the task is in `spec`; only a `question` or `decision_needed` reply from Lead may leave it in `grilling`, waiting for the owner's answer. No `lead.rejected` names the spec's own `prd_path` as "not in the repository". Not proven on fakes: how often a real Lead sends the spec again after the prompt line, so how often the fallback card is needed.

Where: model
Status: passed 2026-12-03 on 02b6283, journey `owner-question` task #108 came back as a spec card after Edit (the Mac thread's account, tag `factory-stable-2026-12-03`, not read from here)
