# The task thread hears of the pull request and the merge

Plan: `docs/plan/phase-5/README.md`, item N13; source: the owner's report of 2026-11-29 that a tenant task was released without a word in its Slack thread. Runs on the owner's Mac stable instance, on a tag that holds N13.

1. In the sandbox channel, bring a small task through spec Approve to Builder.
2. When Builder's first patch is pushed, the task thread gets "Builder opened pull request #N…" with the link.
3. After the merge (and the release, if the repository has one), the thread gets "Done: pull request #N is merged. Task #T is closed." (ru: "Готово: …").

Expect: each line once, even if Builder revises the patch or the train runs again. Not proven on fakes: the real pull request URL from the code host and how Slack shows the link.

Status: pending
