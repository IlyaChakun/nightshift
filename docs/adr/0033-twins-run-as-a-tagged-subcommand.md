---
status: accepted
date: 2026-12-03
---

# Twins run as a subcommand of the one binary, built only with a tag

## Context and Problem Statement

S1 runs the compose stack in CI so the checks that need only the stack and the `fake` harness stop waiting for the owner's Mac (J15). The service cannot run against twins in compose today: the code host's twin (`internal/adapters/github/fake`) is an `httptest` server inside a test with no Git transport, the service always talks to `api.github.com` and clones from `github.com` (`cmd/nightshift/conduct.go`, `githubaccess.go`), and the `fake` chat adapter lives in the service's memory. A twin must become a process another container can reach, without shipping test code or a fake switch in the production binary.

## Considered Options

- A `twin` subcommand of `nightshift`, compiled only with the build tag `twins` (chosen)
- A second binary, `cmd/twin`
- In-process twins in `nightshift serve`, turned on by a setting
- A real Git forge in a container (Gitea or Forgejo) as the code host

## Decision Outcome

Chosen option: "a tagged subcommand", because it keeps one binary and one source of twin behaviour, and the production image cannot start a twin.

- **One binary, two builds.** `cmd/nightshift/twin.go` carries `//go:build twins` and adds `nightshift twin github`. The production build has no such command. The Dockerfile gets a `twins` target that builds with `-tags twins`; only the CI profile uses it.
- **The same twin as the tests.** The subcommand serves `internal/adapters/github/fake`, so T4 scenarios and the CI stack exercise one implementation. The package gets a constructor without `*testing.T`; `New(t, token)` stays for tests.
- **Git over smart HTTP.** The twin serves bare repositories under one root at `/<owner>/<repo>.git` for clone, fetch and push, with the same bearer token as its REST side. A branch's head comes from the bare repository, so `HeadOf` needs no wiring in the stack.
- **The instance names the code host.** `instance.yaml` gets an optional `code_host` block with `api_url` and `git_url`, defaulting to `https://api.github.com` and `https://github.com`. The forge client, the App and the remote of every repository read it. It is per instance, not per tenant, because the service builds one forge for all tenants.
- **Chat stays in memory.** In the CI stack the owner's steps go through the door CLI, and results are read from the book. A chat twin as a process waits until a check needs a chat message's text.
- **No new way out.** The twin runs in the compose profile `ci` on the internal `core` network, so the stack in CI talks to nothing outside.

### Consequences

- Good: S1b to S1d can start the real service, worker and deployer against the twin, and checks with `Where: stack` can move to CI.
- Good: a defect in the twin shows in both the scenarios and the stack, and one fix covers both.
- Bad: the twin binary is a second build of the same source, about one more image build per CI stack run.
- Bad: the twin speaks only the REST subset the adapter uses; a call the adapter adds without the twin fails in the stack, which is the intended signal but costs a twin change each time.

## Pros and Cons of the Options

### A second binary, `cmd/twin`

- Good: no build tag; the production image is untouched by construction.
- Bad: breaks the one-binary rule of `AGENTS.md` for no gain over a tag.

### In-process twins in `nightshift serve`

- Good: no second image and no Git transport between containers.
- Bad: test code and a switch that turns production into a fake ship in the production binary; a wrong setting points a real instance at nothing. It also does not exercise the network path the Mac's defects came from.

### A real Git forge in a container

- Good: real Git and a real web UI.
- Bad: its API differs from GitHub's in check runs, reviews and Actions history, which the factory reads; a new pinned image; still no way to script CI results or reviews.
