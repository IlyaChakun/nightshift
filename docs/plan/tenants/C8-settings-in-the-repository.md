# C8. Tenant settings in the tenant's repository

State: proposed

Source: owner, 2026-11-29 (Mac thread): settings such as the review mode should live in the tenant's repository, so the factory can be set up again from it. Today all of `tenant.yaml` lives in the instance config (`tenants/<name>/tenant.yaml`).

Rule: a setting moves into the repository only when a pull request into that repository cannot use it to weaken a gate, spend money or reach another tenant. Builder's patches cannot touch `.nightshift/` (constitution), but the owner merges other PRs there, and a foreign tenant's people write that repository.

| `tenant.yaml` field | Where | Why |
|---|---|---|
| `schedule` (time zone, quiet hours, morning digest), `language.chat` | repository may set | only when messages go out |
| `review` stricter than the instance's (`all` over `blast_radius`, more reminders) | repository may raise | the instance value is the floor; the stricter one wins |
| `review` lower than the floor, `sla_automerge_hours`, `governance` | instance only | lowering a gate needs the owner outside the repository |
| `people` (owner, approvers) | instance only | a PR adding an approver would let its author approve |
| `repos`, `data_classification` | instance only | ownership and the data rules of the instance |
| `providers`, `budget`, `capacity`, `resources` | instance only | cost and the shared machine |
| `chat`, `tracker`, `docs` adapters and channels | instance only | they name credentials and other systems |

What to do: `.nightshift/settings.yaml` with only the "repository" rows, a schema in `schemas/`, read at start and on the morning tick; the effective review is the stricter of the two; `nightshift config validate` and `tenant doctor` show where each value comes from. The instance file keeps the rest, and the backup covers it.

Check: T1 table of every field (repository value ignored, raised or applied); a T4 scenario where a repository PR that lowers `review.mode` changes nothing.
