# N15 — Lead follows up a task's `AGENTS.md` update

State: proposed

Source: market-brain task #1030 (live check 2026-11-29) and the decision of 2026-11-29 in `docs/decisions.md`: `AGENTS.md` stays protected, so the update a change needs is made in a separate pull request. Today the standard `all.agents-md` says so, but no role does it.

What to do: Builder's result names the `AGENTS.md` lines a change needs; after the task merges, Lead drafts a small `AGENTS.md` pull request through `nightshift` that waits for the owner's review whatever the review mode. `roles/builder.md` and `roles/lead.md` say how.

How to check: a T4 scenario where a merged task with a named update opens exactly one follow-up pull request held for the owner; a live check on the sandbox tenant.
