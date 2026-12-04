---
status: accepted
date: 2026-12-04
---

# A chat with Lead in the web UI, as one more door

## Context and Problem Statement

The owner reaches the factory through a relay: he explains a task to an assistant or types it in Slack, and that hop restates it to Lead. He asked (2026-12-04) for a chat in the web UI: one channel per tenant where he gives Lead tasks, each task its own thread, cards with their buttons, links opening in a new tab, Slack off for a while.

The web UI only reads (ADR 0034). The conversation already lives in the book whatever the chat adapter: the owner's words and Lead's replies are task events, and every card is an outbox message (`docs/research/web-chat-door.md`). The terminal and the MCP door answer it through `doors.Doors` with the chat checks (ADR 0006).

How does the browser become a place to talk to Lead without a second conversation core, a new store, or a hole in the local machine?

## Considered Options

- A web door: a small write API beside the read API that calls `doors.Doors`, and a Chat screen (chosen)
- Keep the UI read only; the owner writes to Lead in Slack or through the MCP door
- A general model chat in the UI that keeps its history at the provider and relays to the factory
- An existing chat UI in front of the MCP door

## Decision Outcome

Chosen option: "a web door", because every part of the conversation exists and only a browser entry is missing, and it is the one option that removes the relay without spending model tokens on it. It serves goals G1 and G2 of `docs/vision.md`.

- **A door, not a core.** A package beside `readapi` holds `POST` routes only; each calls the `doors.Doors` method the MCP tool of the same name calls, with source `web`. The checks are the existing ones; no route moves a task by itself.
- **Channel and threads are a view of tasks.** A tenant's channel lists its tasks as threads, newest activity first, with the tenant's own messages (digest, welcome). A message typed in the channel starts a task, as a top-level chat message does; a message in a thread is the owner's reply on that task.
- **Cards are the chat cards.** A thread shows Lead's question, the spec card and the Decision needed card with their buttons; a decided card shows the choice. Specs, pull requests and previews are links that open in a new tab; the app renders no repository file.
- **History is the book.** The thread is read from task events and outbox cards through one new masked read route. No new table, and nothing is loaded from a provider: an agent transcript is one job's working record in a harness's own format, kept 90 days, not the dialogue with the owner.
- **Freshness by polling.** The open thread asks for what came after the last entry every 2 seconds (chosen, not measured) and stops while the tab is hidden. Lead's reply arrives whole when its job ends, so there is no token stream to carry; server-sent events wait until running status lines are wanted.
- **Local, signed in, guarded against other sites.** The app stays on `127.0.0.1`. The write API is off by default and on per tenant. Writing needs a sign-in: the page asks once for a local door token from the secrets directory and keeps a session cookie the page's scripts cannot read; reading needs none, as today. A write is refused when it is not same-origin (Go's `http.CrossOriginProtection`), when its `Host` is not the app's loopback address, or when its body is not JSON. The read API keeps its four layers; the proxy passes other methods to the door's prefix only.
- **Decisions in reach.** The first slices carry what the remote MCP door carries: add a task, reply, the spec card's and the Decision needed card's buttons. Promote and Hold follow. Settings stay where they are.
- **Slack stays optional, not removed.** The door works on a Slack tenant too, since cards are read from the outbox, so the owner can use both. A tenant drops Slack with `chat: { adapter: inbox }`, as today; what it loses and what must be fixed first is in the research note.

The slices, their checks and the live check: `docs/plan/ui/W11-web-chat-door.md`.

### Consequences

- Good: no relay; a task and its conversation in one place; a new user needs no Slack account.
- Good: the smallest slice (reading threads) changes no protection.
- Bad: the UI stops being read only, which relaxes a protection of ADR 0034; the owner agreed on 2026-12-04 (`docs/decisions.md`, "Taken"). The guards cover other sites in the browser and the sign-in covers a person or process without the token; a process that can read the secrets directory can decide, as it can through the terminal.
- Bad: no phone notification without Slack; a browser notification works only while the tab is open.
- Bad: a feature during the feature freeze; the owner chose to build it now through the stable factory.
- Bad: more screens and routes to keep masked and tested.

## Pros and Cons of the Options

### Keep the UI read only

- Good: nothing to build; one path for decisions.
- Good: Slack already removes the assistant hop.
- Bad: two tools for one task (Slack to talk, the UI to see); Slack stays a required account in practice.

### A general model chat that relays to the factory

- Bad: the relay the owner wants gone, paid in tokens on every message; a second history at one vendor (ground rule 3); a model between the owner's words and a decision.

### An existing chat UI in front of the MCP door

- Good: no frontend of our own.
- Bad: still a model relay with its token cost; cards become prose; a new service, or an account, to run.
