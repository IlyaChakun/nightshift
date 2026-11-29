# I9. An MCP gateway in front of the doors

State: proposed

Source: owner question in the thread "Open the MCP door for claude.ai projects" (2026-11-29), and the project's idea list (internal MCP gateway as its own layer, after the MVP).

The remote door speaks standard MCP over streamable HTTP with a bearer token per tenant (I6). A gateway would sit in front of it as a proxy and could take over:

- the tunnel (ngrok, decision 17) and the choice of tenant by token in `mcpdoor.RemoteMux`;
- sign-in (OAuth for claude.ai connectors) instead of a static bearer;
- one entry for the factory roles, tenants and projects, with per-client tool lists and audit.

The door's tools, its checks and the book events stay as they are, so I6 to I8 need no rework.

Before it is planned: an ADR (at least two options, among them "no gateway, one door per instance"), the egress and account questions it raises for the owner, and a live I8 run as the baseline it must match.
