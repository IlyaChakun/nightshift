# A factory pull request opens with its intent

Plan: `docs/plan/knowledge/README.md`, item K8; source: the owner, 2026-12-02. Runs on the owner's Mac stable instance, on a tag that holds K8.

1. Let the next task of any tenant reach its pull request, one with an approved spec.
2. Open the pull request on GitHub.

Expect: the body's first line is `Intent: <the spec's goal>`, then a blank line, then Builder's summary. A task without a spec shows the first line of the owner's request instead.

Where: model
Status: passed 2026-12-04 on `factory-stable-2026-12-04.3` (c581684): pull request #659 of task 1071 on the factory's own repository opens with `Intent:` and the spec's goal, cut with an ellipsis, then a blank line, then Builder's summary (read through the GitHub API). Not run: a task without a spec.
