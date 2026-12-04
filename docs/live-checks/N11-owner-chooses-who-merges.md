# The owner chooses who merges

Plan: `docs/plan/mvp-followups/README.md`, item N11; source: the owner's message of 2026-11-29 after a plan PR merged on its own while review was off. Runs on the owner's Mac stable instance, on a tag that holds N11, on a tenant whose review is off or `blast_radius`.

1. Start a planning task in Slack. Before the spec, Lead asks whether the factory merges or you look first, and recommends that you look.
2. Choose to look. The spec card shows "Мерж: PR ждёт тебя".
3. Approve the spec. After Builder and the checks, the pull request waits in `human_review` for your Approve on GitHub; it does not merge on its own, and no SLA approval comes.
4. Run a second small task and choose the factory: it follows the tenant's review policy as before.

Expect: `task_timeline` of the first task shows `human_review` until your Approve. Not proven on fakes: how a real Lead asks and records the choice.

Where: outside
Status: passed 2026-11-29 on `factory-stable-2026-11-29.5` (7acf2e5), by the Mac thread's account, raw results `~/nightshift-evals/2026-11-29/live-checks-29.5.txt` (not read from here).
