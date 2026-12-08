# Images are built locally with `docker compose build` (design section 3).
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY schemas ./schemas
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/nightshift ./cmd/nightshift

# The same source with the tag `twins`, which adds `nightshift twin github` (ADR 0033). Only the
# compose profile `ci` builds it; no other stage copies this binary.
FROM build AS build-twins
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -tags twins -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/nightshift ./cmd/nightshift

# nightshift keeps the repository mirrors and applies patches with git, so it needs a base with
# git. It owns /repos; /artifacts belongs to the worker's runner (root), and its group lets
# nightshift read what is written there. A new volume takes this ownership from the image.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS nightshift
RUN apk add --no-cache git ca-certificates \
    && adduser -D -H -u 10001 nightshift \
    && mkdir -p /repos /artifacts \
    && chown 10001 /repos \
    && chown 0:10001 /artifacts \
    && chmod 2751 /artifacts
COPY --from=build /out/nightshift /usr/local/bin/nightshift
# Read-only content of the conductor: role definitions and the standards for checklists.
COPY roles /roles
COPY standards /standards
# Lesson cards every tenant's search finds (design section 28), indexed at start.
COPY lessons /lessons
USER 10001
ENTRYPOINT ["/usr/local/bin/nightshift"]
CMD ["serve"]

# The code host's twin for the CI stack: Git smart HTTP over bare repositories needs only git.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS twins
RUN apk add --no-cache git \
    && adduser -D -H -u 10002 twin \
    && mkdir -p /twin \
    && chown 10002 /twin
COPY --from=build-twins /out/nightshift /usr/local/bin/nightshift
USER 10002
ENTRYPOINT ["/usr/local/bin/nightshift"]
CMD ["twin", "github"]

# The deploy service (design section 17): the only container that holds the Docker socket. It
# checks out a revision with git and runs `docker compose` against the engine. Root, because the
# socket is root's; compose drops every capability and mounts only what it needs.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS deployer
RUN apk add --no-cache git ca-certificates docker-cli docker-cli-compose
COPY --from=build /out/nightshift /usr/local/bin/nightshift
ENTRYPOINT ["/usr/local/bin/nightshift"]
CMD ["deployer"]

# The egress proxy is built from a pinned module version, so no registry digest is needed.
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS smokescreen-build
ARG SMOKESCREEN_VERSION=v0.1.0
RUN CGO_ENABLED=0 GOBIN=/out go install -trimpath github.com/stripe/smokescreen@${SMOKESCREEN_VERSION}

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS egress
COPY --from=smokescreen-build /out/smokescreen /usr/local/bin/smokescreen
USER 10002
ENTRYPOINT ["/usr/local/bin/smokescreen"]

# The worker: the runner runs as root without capabilities except SETUID and SETGID (compose)
# and starts the agent and every project command as uid 20001, which has no access to
# /run/secrets. Debian slim with mise and no language toolchain of its own (ADR 0009): before a
# job the runner runs `mise install` for the toolchain the project pins, into the agent home
# volume, then the project's `setup`. Node and npm are here only for the agent CLIs; make and
# build-essential are what a project's `verify` usually calls. Glibc, because prebuilt
# toolchains and browsers target it. bash is the shell of the agent CLIs' command tool.
# CLAUDE_CODE_VERSION and CODEX_VERSION pin the CLIs; leave one empty to build without it, then
# `nightshift doctor` reports the harness as missing. MISE_VERSION pins mise; empty takes the
# newest package of its apt repository. The Verifier's UI acceptance (skill own/browser-acceptance)
# needs a browser: Debian's Chromium is baked in at build time and PLAYWRIGHT_VERSION pins the
# Playwright library that drives it (in /opt/playwright; the agent's environment is an allowlist, so
# the skill names the paths itself), so nothing is downloaded at run time (design section 12). The
# build fails if Chromium or the library does not load. Leave PLAYWRIGHT_VERSION empty to build
# without the library. PLAYWRIGHT_MCP_VERSION pins the browser tool of acceptance jobs (Playwright
# MCP, in /opt/playwright-mcp; owner decision 2026-11-28): the Verifier browses and saves
# screenshots through it, with no shell. Leave it empty to build without it.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS worker
ARG CLAUDE_CODE_VERSION=
ARG CODEX_VERSION=
ARG MISE_VERSION=
ARG PLAYWRIGHT_VERSION=1.56.1
ARG PLAYWRIGHT_MCP_VERSION=0.0.85
# The base image is pinned by digest; Debian packages are not pinned one by one.
# hadolint ignore=DL3008
RUN apt-get update \
    && apt-get install -y --no-install-recommends bash git ca-certificates curl gnupg jq make build-essential nodejs npm chromium fonts-liberation \
    && install -dm 755 /etc/apt/keyrings \
    && curl -fsSL https://mise.jdx.dev/gpg-key.pub -o /etc/apt/keyrings/mise-archive-keyring.pub \
    && echo "deb [signed-by=/etc/apt/keyrings/mise-archive-keyring.pub arch=$(dpkg --print-architecture)] https://mise.jdx.dev/deb stable main" > /etc/apt/sources.list.d/mise.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends "mise${MISE_VERSION:+=$MISE_VERSION}" \
    && rm -rf /var/lib/apt/lists/* \
    && if [ -n "$CLAUDE_CODE_VERSION" ]; then npm install -g "@anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}"; fi \
    && if [ -n "$CODEX_VERSION" ]; then npm install -g "@openai/codex@${CODEX_VERSION}"; fi \
    && if [ -n "$PLAYWRIGHT_VERSION" ]; then npm install -g --prefix /opt/playwright "playwright-core@${PLAYWRIGHT_VERSION}" \
        && chromium --version \
        && node -e "require('/opt/playwright/lib/node_modules/playwright-core')"; fi \
    && if [ -n "$PLAYWRIGHT_MCP_VERSION" ]; then npm install -g --prefix /opt/playwright-mcp "@playwright/mcp@${PLAYWRIGHT_MCP_VERSION}" \
        && /opt/playwright-mcp/bin/playwright-mcp --version; fi \
    && useradd --uid 20001 --create-home --home-dir /home/agent --shell /bin/bash agent \
    && mkdir -p /work /artifacts /repos \
    && chown agent /work \
    && chown 10001 /repos \
    && chown 0:10001 /artifacts \
    && chmod 2751 /artifacts \
    && mkdir -m 0700 /run/worker-secrets
COPY --from=build /out/nightshift /usr/local/bin/nightshift
# Role instructions and skills are read-only content that the runner gives to the agent.
COPY roles /roles
COPY skills /skills
# Rubric cards for the L4 judge (`nightshift check --standards`), read-only like the roles.
COPY standards /standards
# Stack packs: the static checks that run on a patch after the project's own verify command.
COPY stacks /stacks
ENTRYPOINT ["/usr/local/bin/nightshift"]
CMD ["work"]

# The read-only web UI (ADR 0035): the app is built once with Node, and only static files and a
# pinned unprivileged nginx run. `npm ci` takes exactly the lockfile and runs no install scripts.
FROM node:26.14.0-alpine3.24@sha256:0b8e30cad39525bc7475b098af04fae90f37a981945a51bc129288087ec9129f AS ui-build
WORKDIR /ui
COPY ui/package.json ui/package-lock.json ./
RUN npm ci --ignore-scripts
COPY ui/ ./
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.31.7-alpine@sha256:b5047b9b76845eac124358373c6852377c52e4b05834a47647e955dd91cb8f1e AS ui
COPY --from=ui-build /ui/dist /usr/share/nginx/html
COPY deploy/ui/nginx.conf deploy/ui/start.sh /etc/ui/
ENTRYPOINT ["/bin/sh", "/etc/ui/start.sh"]
