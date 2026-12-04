# A chat with Lead in the web UI: what exists and what is missing

> Verdict: worth building as a door over what exists (ADR 0039). The conversation, its history and its checks are already in the core; the missing parts are one read route, a small write API and one screen. The real costs are a writable UI on the local machine and no phone notification without Slack. Asked by the owner on 2026-12-04; serves G1 and G2 of `docs/vision.md`.

## What already exists

| Need | Where it is today |
|---|---|
| The owner's words on a task | events `task_created` and `owner_message`, masked, with the door they came through |
| Lead's replies and specs | events `lead.reply` and `lead.spec`; every card sent to chat is an outbox row with target `chat`, kept whatever its delivery state and whatever the adapter (`ListTaskChatCards`) |
| Cards that wait for the owner | `doors.Doors.Inbox`: the newest card of a task when it asks something |
| Answering | `doors.Doors`: `AddIdea`, `Reply`, `Approve`, `Edit`, `Reject`, `Continue`, `Revisit`, `Cancel`, each with the chat checks and a recorded source |
| A thread without Slack | the `inbox` adapter: `chat: { adapter: inbox }` in `tenant.yaml` |
| The task's history in the browser | the Task screen's timeline, which already carries the whole text of the owner's and Lead's messages |

So the owner's question "must the history be stored in the database" is answered: it is stored, per task, since the first door. Nothing has to be added to keep it, and it is already the data Lead's numbers (plan item N20) are computed from.

## What is missing

1. A read route that returns a task's conversation as messages (who, when, text, card, buttons, whether decided) and a tenant's tasks ordered by last message. The timeline mixes these with state moves and jobs.
2. A write API for the browser. The read API is `GET` only by four layers (ADR 0035) and must stay so.
3. A Chat screen with a composer and buttons. Every screen today has no form.
4. `doors.Doors` has no Promote or Hold; the promotion card is answered only by a chat button (`Inbox.promotion`).
5. Tenant-level cards (the morning digest, the welcome, command answers) carry no task. The `inbox` adapter stores a card as an event of its task and returns an error for a card without one (read in `internal/adapters/chat/inbox/inbox.go`; not run). A tenant that drops Slack would lose its digest until this is fixed.
6. A general conversation with Lead that is not a task does not exist in any door: a top-level message always starts a task. The channel keeps that meaning; a question about the project is a task Lead answers and closes.

## History from the provider: no

An agent session's transcript is the working record of one job (tool calls, file reads), written by the harness in its own format to the `artifacts` volume and kept 90 days (design section 14). It is not the dialogue with the owner, it differs per harness, and reading it back through a vendor would break ground rule 3. The book already holds the dialogue in one form for every harness.

## Safety of a writable local page

The app is served on `127.0.0.1` with no login; the proxy adds the API token, so the browser holds none. That is safe for reading. For writing, two threats appear:

- **Another site in the same browser** sends a `POST` to the loopback address (cross-site request forgery), or points its own name at `127.0.0.1` (DNS rebinding). Answer: refuse a request that is not same-origin, using `http.CrossOriginProtection` of the Go standard library (present in the repository's Go version, checked with `go doc`); refuse a `Host` other than the app's loopback address; accept JSON bodies only. The `Host` check against rebinding is general knowledge here, **unverified** by a source read in this session.
- **A local process** can call the page as the browser does. Nothing in the app stops it, as nothing stops a local process from running the terminal door. The remote MCP door has the same property for whoever holds its token.

The owner allowed writing on 2026-12-04; ADR 0039 adds a sign-in with a local token for it. Access from another machine stays out of scope, as in ADR 0034.

## Dropping Slack for a tenant

It is one line of `tenant.yaml` today and the web door does not require it: the door reads cards from the outbox, so it works beside Slack. Before Slack is dropped for a tenant the owner relies on: item 5 above is fixed; the owner accepts that a closed browser tab means no notification (the morning digest then shows only when the page is opened); quiet hours and reminders have nothing to hold back. Recommendation: use both for a week, then drop Slack for the sandbox tenant first.

## Prior art

Read as search summaries only on 2026-12-04; the pages themselves could not be opened from this session (hosts refused), so every line is **unverified**:

- [Open SWE](https://docs.langchain.com/labs/swe/usage/ui): a web UI with a thread per task, a pause for the plan with accept, edit or reject, and messages accepted while the agent runs. The same shape as channel, thread and spec card.
- [OpenHands](https://docs.openhands.dev/openhands/usage/api): a web UI over a REST API with a conversation list.

Neither changes the design: both are their product's only door, and ours is a fourth door over the same commands.

**Checked:** `internal/control/doors/` (`doors.go`, `chat.go`, `promotion.go`), `internal/adapters/chat/inbox/inbox.go`, `internal/control/outbox/chat.go`, `internal/observability/summary/timeline.go`, `internal/experience/readapi/readapi.go`, `deploy/ui/nginx.conf`, ADR 0006, 0034, 0035, design sections 7 and 15, `go doc net/http.CrossOriginProtection`. **Inferred:** item 5 (code read, not run); the sizes of the slices. **Not checked:** the prior-art pages; any behaviour on a running stack. **Confidence:** high on what exists, medium on the safety list.
