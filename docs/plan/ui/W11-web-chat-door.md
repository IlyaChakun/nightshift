# W11. A chat with Lead in the web UI

State: open

Source: the owner, 2026-12-04: a chat tab in the web UI, one channel per tenant, each task a thread, cards with buttons, so tasks go to the factory without a relay. Decision: ADR 0039; what exists and what is missing: `docs/research/web-chat-door.md`. The owner chose on 2026-12-04 to build it now, as an exception to the feature freeze, by a direct thread for speed (`docs/decisions.md`, "Taken"); he allowed the UI to write the same day. Only the production button of W11d waits, for question 32.

Done when: on the owner's Mac a task typed in the Chat screen reaches `released` with every owner step taken in the browser, while the same tenant's Slack shows the same cards (live check `docs/live-checks/W11-web-chat-door.md`, written with W11b). This is the web UI's row of goal G1.

Rules: no new conversation logic, each write route calls the `doors.Doors` method the MCP tool of the same name calls; no new table for history; the read API keeps its four read-only layers; the write API is off unless the tenant turns it on; nothing new to allow (no egress host, account or paid service).

One slice, one PR, under ~400 changed lines; each adds or updates its live check.

- [x] W11a (built, live check pending). `feat(readapi,ui): the Chat screen, read only` — a `GET` route for a tenant's threads (tasks by last message, with what waits for the owner) and one for a task's conversation (the owner's messages, Lead's replies, cards with their buttons and whether decided), built from task events and outbox cards and masked as the timeline is; keyset `after` for new entries. The screen: tenant picker, channel, thread; links open in a new tab; a waiting card says where it is answered, as Overview does; the open thread polls every 2 seconds (chosen, not measured). Changes no protection. Check: T1 per handler, T3 on Postgres for order and masking of a planted secret, Playwright with the `GET`-only check.
- [x] W11b (built, live check pending; one PR with W11a, a direct build for speed). `feat(webdoor): add a task and reply from the browser` — a package beside `readapi` with `POST` routes for a new idea and a reply, source `web`; a sign-in with a local door token made by `deploy/init-secrets.sh`, kept as a session cookie scripts cannot read, required by every write; same-origin, `Host` and JSON checks; the proxy passes non-`GET` requests to the door's prefix only; a per-tenant switch in `tenant.yaml` (skill `change-schema`), off by default; the composer in channel and thread. Updates ADR 0034's read-only wording, `ui/AGENTS.md`, `docs/secrets.md` and the runbook. Check: T1, T3 that the event equals the terminal door's but for its source, T6 that a cross-site `POST`, a foreign `Host`, a write without the session and the worker network are refused, Playwright that only the Chat screen writes.
- [x] W11c (built, live check pending). `feat(webdoor): card buttons` — approve, edit, reject, continue, revisit and cancel with the card version; a note field for edit and revisit; a replaced card is refused and the new one shown. Check: T1, T3 against the same cases as the MCP door's decisions, Playwright per button.
- [x] W11d (built without the production button, live check pending). `feat(doors,webdoor): Promote and Hold` — `doors.Doors` gets the two decisions of the promotion card (today only a chat button reaches them), then the browser's buttons. A production environment's button is offered only if the owner says so (question 32). Check: T3 with the promotion cases of `internal/control/doors`.
- [x] W11e (built, live check pending; the outbox row is the stored message, the adapter no longer fails on it). `fix(inbox): a tenant without Slack keeps its digest` — the `inbox` adapter stores tenant-level cards (digest, welcome, command answers) and the channel shows them; a browser notification when a card starts to wait while the tab is open; a runbook page on working without Slack and what is lost (no notification with the tab closed). Check: T3 that a digest for an `inbox` tenant is stored once and listed, a live run of the sandbox tenant without Slack.

Order: W11a, then W11b to W11e as numbered. W11a and W11c touch `ui/` and `schemas/readapi.yaml`, shared with the UI stream's other items: one thread at a time on those files.

Later, not items: status lines pushed by server-sent events, settings and switches in the browser, a login for access from another machine, attachments and voice.

Not verified: everything here is designed, not built; the sizes of the slices are estimates.
