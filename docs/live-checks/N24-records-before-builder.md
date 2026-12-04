# A dependency without a record stops Builder, and Lead writes the record

Plan: `docs/plan/mvp-followups/README.md`, item N24; source: market-brain task 1045 (2026-12-03), where three Builder rounds disputed `dependency.no-research-record` until the budget ran out, and the N19 and N22 live checks of the same night. Runs on the owner's Mac stable instance, on a tag that holds N24, in the sandbox channel.

1. Post a task that needs a new library, as in step 2 of [`N19-lead-asks-together.md`](N19-lead-asks-together.md); answer Lead's card with its option number and a remark ("1, без PDF").
2. Approve the spec and let Builder run; read the task with `nightshift status --task <id>`.
3. Read the worker log of the Lead jobs for "basis paths checked".

Expect: no `lead.rejected` for the option number; the spec lists an ADR in `adr_paths` that Lead returned in `documents` (no task gives Builder the ADR), and its "Considered Options" names the package as the manifest does; if Builder's patch still adds a package no ADR names, the next event is `research.requested` with the package name, not a `builder.returned`; every Lead reply that passes the chat rules leaves one "basis paths checked" line. Not proven on fakes: whether a real Lead names packages exactly, and the real check's finding on a real manifest.

Where: model
Status: pending
