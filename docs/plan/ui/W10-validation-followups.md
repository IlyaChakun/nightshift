# Web UI: what the validation left open

State: proposed

Source: the owner's user-view validation of the UI, 2026-12-03 (`/mnt/project-files/factory-ui-validation-2026-12-03.md`; sections 3 and 5). W9 fixed the wrong data and the confusing numbers; these remain.

Done when: the owner has used the app on real data and each item below is merged or dropped. Each item ends with a browser walk of the screen on the real instance, as in `docs/live-checks/W9-ui-validation-fixes.md`.

- [ ] W10a. `feat(ui): Activity and the task log, one line per job` — "builder ran 4 min on claude-sonnet-5-5, $0.86, opened PR #40", setup, turn and check folded under it, payloads as sentences, rows of one task grouped under one title.
- [ ] W10b. `feat(ui): Decisions render the digest` — bold, lists and links instead of Slack markup, headed "Snapshot from" plus its time; a pull request shown as a link or not at all.
- [ ] W10c. `feat(ui): tenant documents` — a tenant declares where its plan, status and live checks are (pack or config field); Tenants links them and hides what is not declared.
- [ ] W10d. `fix(build): stamp the running tag` — the stable instance reports `dev` because the build is not given `VERSION`; pass the tag and commit so the header shows them.
- [ ] W10e. `feat(ui): Agents show the effective model per role` — Builder and Reader show the model they ran on; Lead's access worded as what it is.
- [ ] W10f. `feat(ui): Rules for the tenant's stacks` — the tenant's stack cards first, the rest folded; one line for each rule without a card; the scope of the counts stated.
- [ ] W10g. `feat(ui): Health says more` — worker heartbeat, failed jobs and limit hits in 24 h, last backup, queue age; lines never recorded greyed out.
- [ ] W10h. `fix(ui): small things` — unknown tenant message, phone table headers, time zone named once per page, Spend "By day" showing empty days, the `unknown` model line explained, Memory search not repeating the page, Overview CI signal lines and task links.
- [ ] W10i. `feat(ui): live strip and task story` — each running job with role, task, tenant, elapsed time and budget used; per task each build and review round with outcome and cost.
- [ ] W10j. `feat(ui): live checks, cost questions, memory provenance, decisions history, search` — validation section 5, items 3 to 10, in the owner's order of value.
