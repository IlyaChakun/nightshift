# internal/observability/summary

Builds the morning summary, the digest and the `/ns status` answer for one tenant from the book
(design sections 8 and 27). It is plain SQL and text; no model writes it.

- `Build` reads, `Format` renders. Keep the numbers in SQL and the wording in `Format`.
- The queries are in `internal/data/book/queries/summary.sql`; after a change run `make generate`.
- Only `Finished`, `LimitHits` and `FallbackJobs` depend on the `since` window. The rest covers all tasks.
- State groups come from `flow` (`WaitsForOwner`, `InProgress`); a new `flow.State` is
  classified there. Ended states are in neither on purpose.
- `Finished` counts `task.moved` events to `released`, `merged_by_team` or `handed_off`; `MergeStats`
  leaves out `handed_off`. A new end state needs both queries.
- "Without your changes" means no `task.moved` event with `payload->>'event' = 'request_changes'`.
  Renaming that event makes every merge clean.
- `ProviderJobsSince` counts only jobs with `exit_reason` `done` or `rate_limit`. Fallback providers
  are passed in by the caller; not read from config.
- `Format` divides by `Merged`.
- Message: head first, blocks joined by `sep` (`---`, a Slack divider): needs you, what changed
  (`work.go`: by title type), plan, merges, decisions, health (only when wrong), conclusion. Each
  fact once. Head, needs you, merges and a non-empty conclusion always show; `Digest.optional`
  lists the rest in the order `fit` tries them.
- `Build` takes `until` from the caller; the digest passes the tenant's zone. `BuildPlan` errors add nothing.
- "Unreviewed": title not `docs…`, no "Reviewed by". Listed: protected, unreviewed, `Digest.Factory`;
  `needsYou` drops a task replaced by a later one of the same title.
- `Timeline` gives one task's history for `nightshift status --task`; `reason` reads a failed job's
  `stopped` or `error` key; a new key goes there. It shows the asked `model`
  and `effort` and `usage.model`.
- `lead.go` (N20) counts Lead's spec cards; an event that corrects Lead goes into `countCards`.
