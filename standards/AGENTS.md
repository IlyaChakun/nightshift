# standards/

Rule cards the core turns into each role's L0 checklist (design section 9; package `internal/assurance/standards`). The worker image copies this folder read-only to `/standards`, where a card's page is read.

## Map

- `industry/<stack>/<name>.yaml`: a card for projects that list that stack in `project.yaml`; a `<name>.md` beside it is the page the checklist points to; `files/` holds tool configs that `nightshift standards sync` copies.
- `industry/all/`: cards for every project, whatever its stacks: `AGENTS.md`, documents, notes and the quality bar of any language.
- `industry/docs/`: document rules and rubrics, applied by document kind (`nightshift check`).

## Rules

- A card has `id`, `title`, `status`; only `active` cards reach the checklist, as one line, so keep the title one sentence.
- A project overrides a card in its own repository (the `.nightshift` folder, design section 17) with a `reason`; cards at the `factory` level cannot be overridden.
- Test: `go test ./internal/assurance/standards ./cmd/nightshift -run 'TestChecklist|TestAgents'`.
