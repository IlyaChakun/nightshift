# Remote door from claude.ai through ngrok

Plan: `docs/plan/doors/README.md`, items I6 and I8; decisions 7 and 17. Runs on the owner's Mac stable instance.

1. Paste the ngrok authtoken into `deploy/secrets/ngrok_authtoken`; give two tenants `mcp.remote.listen: 127.0.0.1:8765` and each its own `tenants/<name>/mcp_token`; restart `nightshift`.
2. `NIGHTSHIFT_TUNNEL_URL=https://<name>.ngrok-free.app docker compose --profile tunnel up -d tunnel`; the log shows the tunnel online.
3. In claude.ai add one custom connector per tenant: URL `https://<name>.ngrok-free.app/mcp/<tenant>`, "No sign-in", header `Authorization: Bearer <token>`. Ask each for `status`; one tenant's token on the other's path answers 401.
4. Without a token, and with a wrong one, `curl -X POST` to the URL answers 401.
5. Start a second agent on the same domain (or leave another project's agent running): the tunnel log says "already online from another ngrok agent" once per retry and `docker compose ps` shows no restart loop.
6. Point Codex at the same URL with `bearer_token_env_var` and call `status`.

Expect: each connector lists only its own tenant's tasks; the `Authorization` header passes ngrok unchanged; a decision made there records the actor `mcp-remote`. Not proven on fakes: the retry script under the image's busybox ash, the ngrok image's `ngrok http --url` flag and `NGROK_AUTHTOKEN` variable (ngrok's docs could not be read from the cloud session, 2026-11-29), whether a static-token connector is a beta for this account (design section 25), whether the tunnel reaches `nightshift-door:8765` on the door network and nightshift binds that alias's address, and whether it comes back after `docker compose restart nightshift`.

Where: outside
Status: pending
