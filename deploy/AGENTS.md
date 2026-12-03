# deploy/

The compose stack of one instance, its egress allowlists, backups and the upgrade of the stable instance (design sections 3, 16 and 17).

## Map

| Path | What |
|---|---|
| `docker-compose.yml` | every service, network and secret; profiles `deploy` (the deployer), `obs` (Grafana), `tunnel` (ngrok for the remote door) and `ui` (the read-only web UI on `127.0.0.1:3100`) |
| `docker-compose.sublease.yml` | the subscription lock all stacks share (ADR 0036) |
| `docker-compose.ci.yml`, `ci/` | the CI stack (profile `ci`): a twin as the code host, a synthetic tenant, the fake harness; `make smoke` runs it (ADR 0033) |
| `egress-acl.yaml` | the worker's HTTPS allowlist (`egress`) |
| `egress-preview-acl.yaml` | the worker's plain http, previews only (`egress-preview`, ADR 0028) |
| `egress-install-acl.yaml`, `egress-ci-acl.yaml` | tool hosts for `toolchain`; hosts for the CI runner |
| `egress-config.yaml` | Smokescreen settings shared by every proxy |
| `init-secrets.sh` | creates missing secrets, keeps the rest |
| `upgrade.sh`, `legacy-home.sh` | check a commit, then move the stable instance to it |
| `backup/`, `postgres/`, `grafana/` | dumps and restic, the book's roles, dashboards |
| `tunnel/start.sh` | the ngrok agent of the `tunnel` profile (remote MCP door) |
| `ui/` | the `ui` profile's nginx and its `start.sh`; `scripts/ui-image-check.sh` checks the image on an engine |

## Rules

- A new allowlist host, a wider range or a new network with a way out is an owner decision (`docs/decisions.md`).
- `upgrade.sh` and `scripts/stable.sh` both run the `deploy` profile, so the check covers the deployer the stable instance starts; only the stable instance runs `obs`.
- A service on `preview` or `internet` says why in its comment.

## Tests

`go test ./deploy/` covers the compose files and scripts; `make engine-test` runs the deployer's recipes on a real Docker engine.
