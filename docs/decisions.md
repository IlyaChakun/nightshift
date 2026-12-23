# Pending decisions

The one list of questions that wait for the owner. Other documents link here and do not keep their own
lists. Limit: 80 lines.

Each entry has a question, the recommended option, whether it can be undone, and the date it was asked.
Rule (the owner's project instructions, see "Taken"): an entry marked **reversible** that is older than 24 hours is taken
with its recommended option by the session that finds it, recorded in the PR, and moved to "Taken". An
entry about secrets, egress, schemas, gates, the review policy, a new dependency or anything
irreversible is never taken that way.

## Waiting

| # | Question | Recommended | Undoable | Asked |
|---|---|---|---|---|
| 3 | Repository licence | Pick one before outside contributions | no | 2026-11-25 |
| 4 | The commit email in public history | Leave it, or rewrite history (breaks PR refs) | no | 2026-11-25 |
| 5 | Delete branch `test/ci-red` and merged branches | Delete | yes | 2026-11-24 |
| 9 | Security leftovers after #202: CI verdict edge cases that fail closed or are unverified; details in the thread "Harden public repo security" | Handle in a follow-up PR | yes | 2026-11-25 |
| 20 | Lead at `medium` effort while grilling, `high` for the spec turn (you chose `high` for Lead on 2026-11-26) | Yes, after L7a's numbers | yes | 2026-11-26 |
| 22 | A write boundary for Verifier review jobs that does not depend on the CLI's tool settings: a read-only worktree mount and a private HOME and temporary directory per job (ADR 0029 covers acceptance jobs only) | Plan it as a follow-up item | yes | 2026-11-28 |
| 27 | Where a deploy credential lives when the first remote environment comes: with the tenant's CI or GitOps agent where the target has one (the factory holds nothing; starting a CI deploy needs the GitHub App's Actions write permission), else as a file per environment on the instance, read only by that environment's deploy job | That order; each secret and host still asked one by one | yes | 2026-12-04 |
| 28 | Text an agent wrote may reach a prompt once it merged into the tenant repository by pull request (ADR 0038, proposed). It relaxes "agent text never enters a prompt" (design section 13), a protection against memory poisoning; without it project knowledge grows only when a person writes it. Asked only if the replay test K12a shows a gain | Yes, with the limits in the ADR: only the task's own diff, spec and check output as sources, caps, a source per entry | yes | 2026-12-04 |
| 32 | Promote to a production environment from the browser (W11d). Today that button exists only in Slack, which the owner stops using (see "Taken"); without it the production button is reached only from the terminal. Asked when W11d starts | Yes on the local page, the same trust as the local terminal | yes | 2026-12-04 |

## Taken

- 2026-12-14 (the 24-hour rule above; asked 2026-12-10, reversible, no answer): question 33 taken as recommended. The freeze's week starts the day the first deploy (E7, `docs/live-checks/E7a-first-deploy-card.md`) passes live; that check is still pending, so the week has not started. Undo: ask question 33 again.

- 2026-12-09 (the 24-hour rule above; both asked in November, reversible, no answer): question 21 taken, a project thread hands off near 200k tokens of context (`docs/plan.md`, `scripts/thread-size.sh`), and routine threads (relays, status, docs-only pull requests, Mac briefs) run on Sonnet 5.5. Question 24 taken as recommended: no "Review as is" button; the Decision needed card says "(draft)", and the review gate is unchanged. Undo: restore 250000 in the script and the plan; ask question 24 again.

- 2026-12-04 (owner, project chat 17:48 UTC: "убери токен из юай пока что … это сам все же локально", "drop the token from the UI for now, it is all local"): the web chat door has no sign-in. Its guards stay: the page is published on `127.0.0.1` only, the proxy answers 421 to any but a loopback host name and passes `POST` only under `/door/`, the door refuses a cross-site request and a body that is not JSON, and each tenant turns writing on with `web.write`. A process on this machine that reaches the port can decide, as it can through the terminal. Undo: bring back the sign-in of #657.
- 2026-12-04 (owner, project chat 13:31 UTC, after asking why it takes so long: "ты можешь разработать какие-то фичи не фабрикой а своим потоком чтобы ускорить?", "can you build some features with your own thread, not the factory, to speed up?"): the chat with Lead in the web UI (W11) is built by a direct thread, not as factory tasks; this changes the entry on question 31 below. Each pull request says so, as the feature freeze asks of a direct change.

- 2026-12-04 (owner, project chat 13:28 UTC, answering whether the UI may write: "мне нужен полноценный юай локально который заменит и тебя и слак", "I need a full local UI that replaces both you and Slack"; Slack stays built and is not used): question 30 taken. The web UI may write through the chat door of ADR 0039, on the local machine only, with a sign-in by a local token and the guards against other sites. It relaxes "the UI only reads" of ADR 0034. All slices of plan item W11 are built by the stable factory, one at a time.

- 2026-12-04 (owner, decision card in the thread "Design a chat with Lead in the factory UI", 13:08 UTC: "Фабрика сама, сейчас", "The factory itself, now"): question 31 taken. The chat with Lead in the web UI (plan item W11, ADR 0039) is built now as an exception to the feature freeze, as tasks the stable factory builds for itself, the read-only slice W11a first; a slice the factory cannot build is stopped and reported as a finding, not finished by a direct pull request. Changed the same day, see the entry on the direct build.

- 2026-12-04 (owner, project chat 12:16 UTC, answering the audit summary: "я согласен что ты предлагаешь делать", "I agree with what you propose to do"): question 29 taken, with the plan of `docs/research/factory-value.md`, option 1. K11 and the replay test K12a are open. The stop rule, as the owner set it at 12:19 UTC (in English: the idea is a Go app that aggregates development and gives access to memory, and cutting it to a wrapper loses that): the factory is never cut to a wrapper around a coding CLI. If K12a shows no gain, that knowledge format is rejected and the next weak spot or format is tested; memory, search and the single interface stay. Order: find weak spots, fix them (K11), then improvements. ADR 0038 stays proposed, and question 28 is asked only after a gain.

- 2026-12-04 (owner, project chat 11:40 UTC: "окей делай, все ошибки что находим в процессе валидации чиним, контролируй процесс", "ok, do it; fix every error we find during the validation; control the process"; the answer to a four-point list whose point 4 said the coordinator may approve the spec of a simple task on the factory itself; typos corrected): the coordinator may approve the spec of a simple task on the `nightshift` tenant. Whether it reaches past that day's validation is the coordinator's reading, recorded 2026-12-23. It does not cover approving or merging a pull request, or any other tenant. Undo: the owner says so, and every spec waits for the owner again.

- 2026-12-04 (owner, project chat 11:37 UTC: "деплой нам в любмо случае нужен но после этого я согласен что больше мы фичи не делаем и занимаеся только улушчением и тестами", "we need deploy anyway, but after that no more features, only improvement and tests"): feature freeze for the factory, stated in `docs/plan.md`. Tenant deploy stage 1 finishes; then only live checks, their fixes, tests and improvements. Work on this repository goes through the factory first. Exit: one week in which the factory does its own work and the owner finds no defect we missed.

- 2026-12-04 (owner, decision card in the thread "Design tenant deploy pipelines and secrets", 10:33 UTC: "Да, только этап 1", "Yes, stage 1 only"): question 26 taken: build tenant environments, stage 1 (a local environment only, deploys without a model, a failed deploy opens a task, a screen of what runs where; ADR 0037, `docs/plan/environments/README.md`). No secret, host or account; stage 2 waits for a tenant with a remote environment.

Decisions taken up to the close of the MVP (2026-12-03 and earlier) are in [`docs/mvp/decisions.md`](mvp/decisions.md). They still hold unless a later entry here changes them.
