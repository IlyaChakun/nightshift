# The task thread hears of the pull request and the merge

Plan: `docs/plan/mvp-followups/README.md`, item N13; source: the owner's report of 2026-11-29 that a tenant task was released without a word in its Slack thread. Runs on the owner's Mac stable instance, on a tag that holds N13.

1. In the sandbox channel, bring a small task through spec Approve to Builder.
2. Within a tick of Builder's first push, the task thread gets "Builder opened pull request #N: (its link). I write here when it is merged."
3. When the train merges it, before any release, the thread gets "Done: pull request #N is merged." (ru: "Готово: …"). A team tenant gets the same line when the team merges on the code host.

Expect: each line once, even if Builder revises the patch or the train runs again. Not proven on fakes: the real pull request URL from the code host and how Slack shows the link.

Where: outside
Status: passed 2026-11-29 on `factory-stable-2026-11-29.5` (7acf2e5), by the Mac thread's account, raw results `~/nightshift-evals/2026-11-29/live-checks-29.5.txt` (not read from here).
