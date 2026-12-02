# lessons/

Factory lesson cards (design section 28): neutral notes from real runs that every tenant's search finds. `nightshift serve` indexes this folder at start under the factory scope (package `internal/knowledge/lessons`).

## Rules

- One card per file, `<id>.yaml`, with `id`, `title`, `symptom`, `cause`, `fix`, `notice` and `status` (`active` or `retired`); at most 150 words.
- No tenant, repository, person or site name: a card must hold for any project.
- A card arrives only by a reviewed pull request here. Test: `go test ./internal/knowledge/lessons`.
