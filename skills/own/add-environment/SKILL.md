---
name: add-environment
description: Plan a task that adds or changes a deploy environment (local, staging, production) or its deploy target, recipe, smoke check or rollback. Use when an idea says deploy, release, environment, staging, production or rollback.
---

# Add an environment

An environment is a place where a merged revision of `main` runs, in the tenant's promotion order (design section 17, "Environments and promotion"; ADR 0037). Two layers hold it, and the spec respects both:

- **`tenant.yaml`, the owner's layer:** the environment's name, its order, `promote: auto | button`, `production`, and the exact secret names and hosts it may use. A task never adds an environment, a secret name or a host there, and never turns a `button` into `auto`.
- **`.nightshift/project.yaml`, the project's layer:** `environments.<name>` with `release`, `rollback` and `smoke` (a project command, or `{ kind: compose-local, file: <recipe> }`) and the `secrets` and `hosts` it uses from the tenant's list.

## Before the spec

1. Read `tenant.yaml`'s `environments` and the project's `environments` (or its `capabilities` block, for a project that predates environments). If the environment is not in the tenant's list, stop: ask the owner to add it, with the name, `promote`, `production`, the secret names and the hosts, and say why each is needed. That is an owner decision, not a task.
2. Prefer a target that needs no credential: `compose-local`, or a target that pulls from git. A factory-held secret is the last choice; name it, never ask for its value.

## The spec names

- **Target:** which environment, and the kind (`compose-local` or a project command).
- **Recipe:** the file path in the repository (`deploy/<env>.yml`) or the command. Recipes and the scripts they run are blast radius `critical`, so the owner reviews each change; say so on the spec card.
- **Health check:** the `smoke` command and what it proves (a URL that answers, a version string, a query that returns). Without smoke a broken deploy counts as released.
- **Rollback:** how the environment returns to the revision before. A `production` environment without a rollback leaves a failed revision running; name it as a risk if the owner accepts that.
- **Secret names and hosts:** each one, and that it is already in the tenant's list for this environment. Never a value.

Each item becomes an acceptance criterion a test or `nightshift tenant doctor` can check, for example: "Given the recipe, when `tenant doctor` runs, then `environment staging` is ok".

## Do not

- Do not write `tenant.yaml`, secrets or egress lists; the owner does (`AGENTS.md`, "Ask before you do it").
- Do not keep `capabilities.release` beside `environments`: the schema refuses both.
- Do not promise a deploy to a `button` environment: it waits for a person's click on its card.
