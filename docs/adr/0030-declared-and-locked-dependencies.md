---
status: accepted
date: 2026-12-02
---

# Install what a project declares, locked, from a reviewed list of hosts

## Context and Problem Statement

Installing the tools and packages a project declares is expected work for the factory: a task cannot build or test without them. The question is how to keep control of where they come from. On 2026-12-02 a tenant's first code task stopped before Builder started: the project pinned Node and Go in `mise.toml` with `lockfile = true` and no `mise.lock`, so `mise install` wrote a lockfile for the default platform set, which includes `linux-x64-musl` and `linux-arm64-musl` ([mise `lockfile_platforms`, v2026.11.14, read 2026-12-02](https://github.com/jdx/mise/blob/v2026.11.14/settings.toml)). Node's musl builds live only on `unofficial-builds.nodejs.org`, which signs none of its checksum files ([mise `src/plugins/core/node.rs`, read 2026-12-02](https://github.com/jdx/mise/blob/v2026.11.14/src/plugins/core/node.rs)). The install proxy refused that host, and the owner saw only "the Builder job ended with error". The worker image is Debian with glibc, so the musl entries were never needed: the runner deletes the lockfile the install writes before the agent starts (`runner.restoreToolLocks`).

## Considered Options

- Declared and locked: the project's `mise.toml` and lockfiles say what to install, the factory resolves only the platform it runs on, a reviewed install allowlist holds the tool hosts, and a refused host is named to the owner.
- Approve hosts one by one as tasks hit them (the state before this ADR).
- A caching mirror or artifact registry for every ecosystem (Athens for Go exists, ADR 0008; Verdaccio or a Nexus-like registry for npm, PyPI and tool archives).
- Per-tenant allowlists derived from each project's lockfiles.
- A musl (Alpine) worker image, or a second image per libc.

## Decision Outcome

Chosen option: "Declared and locked", because it removes the cause instead of widening the list, needs no new service, and keeps the owner's decision for each new host.

- The toolchain service and the runner run `mise install` with `MISE_LOCKFILE_PLATFORMS` set to the worker's own platform (`linux-x64` or `linux-arm64`). The lockfile it writes is thrown away anyway, so mise resolves no musl, macOS or Windows builds and reaches no host for them.
- A failed install names the hosts of the downloads that failed, and the escalation card carries that first line, so the owner reads which host the proxy refused and where the list lives (`deploy/egress-install-acl.yaml`).
- Hosts stay in two reviewed lists: tool archives in `deploy/egress-install-acl.yaml` (only the toolchain service), package registries in `deploy/egress-acl.yaml` (the worker). A new host is still an owner decision recorded in `docs/decisions.md`.
- Integrity comes from the project's own lockfiles: `go.sum`, `package-lock.json` and a committed `mise.lock` pin checksums; mise checks the checksums a lock holds.

### Consequences

- Good: no new host or service; fewer downloads per install; the owner sees the refused host by name.
- Good: a project that commits `mise.lock` gets checksummed tool archives for every machine that uses it.
- Bad: a project without `mise.lock` installs tools without a checksum pin; `unofficial-builds.nodejs.org`, approved on 2026-12-02 for this incident, stays on the install list until the platform setting is proven live, then goes.
- Bad: the allowlist is still one list for all tenants; a tenant of another person may need its own (plan item M3c and its neighbours).

## Pros and Cons of the Options

### Approve hosts one by one

- Good: nothing to build.
- Bad: every new tool or platform stops a task, and the list grows with hosts no job needs, such as the musl host here.

### A caching mirror or artifact registry

- Good: one place for audit and offline installs; the hosts behind it are the mirror's business.
- Bad: one more service per ecosystem to run, back up and upgrade on the owner's Mac; it moves the allowlist into the mirror instead of removing it. Worth it when the factory runs many tenants or needs offline builds.

### Per-tenant allowlists

- Good: one tenant's hosts do not open for another.
- Bad: Smokescreen tells clients apart only by mTLS certificate, so it needs a proxy or certificate per tenant; not needed while one person owns every tenant.

### A musl worker image

- Good: musl builds would run.
- Bad: the musl builds are the unofficial, unsigned ones; glibc builds are the signed default. The problem was the extra platforms, not the image.

## More Information

Prior art: mise lockfiles, `docs/prior-art.md`. Design: section "Project toolchains in the worker" in `docs/design/03-execution.md`. Plan item: `docs/plan/tenants/C14-declared-dependencies.md` (proposed file of the tenants stream).
