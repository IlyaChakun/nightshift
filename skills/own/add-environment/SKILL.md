---
name: add-environment
description: Plan a task that adds or changes a deploy environment (local, staging, production) or its deploy target, recipe or health check. Use when an idea says deploy, release, environment, staging, production or rollback.
---

# Add an environment

An environment is a place where a merged revision of `main` runs, in the tenant's promotion order (design section 17, "Environments and promotion"; ADR 0037). Three parts hold it, and each has its owner:

- **`tenant.yaml`, the owner's:** the environment's name, its order, `promote: auto | button`, `production`, and the exact secret names and hosts it may use. A task never changes it.
- **`.nightshift/project.yaml`, the owner's too:** `environments.<name>` with the `release` target and the `secrets` and `hosts` it uses from the tenant's list. The Builder may not edit `.nightshift/`, so this entry is an owner step (the `configure-tenant` skill, or by hand), never a Builder task.
- **The recipe, the Builder's:** the compose file in the repository (`deploy/<env>.yml`) and its health check. A change to it is blast radius `critical`, so the owner reviews it.

## Before the spec

1. Read `tenant.yaml`'s `environments` and the project's `environments` (or its `capabilities` block, for a project that predates environments). If the environment is not in the tenant's list, stop: ask the owner to add it, with the name, `promote`, `production`, the secret names and the hosts, and say why each is needed.
2. The deployer runs one target today: `release: { kind: compose-local, file: <recipe> }` (without `file` it takes the compose-local preview's recipe). Anything else, a remote host or a project command, is stage 2 of ADR 0037: say so and do not plan it as ready.

## The spec names

- **Target:** which environment, and the exact `environments.<name>` entry the owner adds to project.yaml. Put it in the PRD and list it in `non_goals` as the owner's step, so Builder does not try it.
- **Recipe:** the file path in the repository and the services it starts.
- **Health check:** a compose `healthcheck` on the entry service of the recipe, and what it proves (a URL that answers, a version string). It gates the release: a failed one returns the environment to the revision before. `smoke` and `rollback` commands in project.yaml are recorded but not run yet.
- **Rollback:** automatic, to the revision before; on a first deploy there is none, and the failed revision keeps running. Name that as a risk for a new `production` environment.
- **Secret names and hosts:** each one, and that it is already in the tenant's list for this environment. Never a value. A local environment needs none.

Each item becomes an acceptance criterion a test or `nightshift tenant doctor` can check, for example: "Given the recipe and the owner's entry, when `tenant doctor` runs, then `environment staging` is ok".

## Do not

- Do not write `tenant.yaml`, project.yaml, secrets or egress lists in a task; the owner does (`AGENTS.md`, "Ask before you do it").
- Do not keep `capabilities.release` beside `environments`: the schema refuses both.
- Do not promise a deploy to a `button` environment: it waits for a person's click on its card.
