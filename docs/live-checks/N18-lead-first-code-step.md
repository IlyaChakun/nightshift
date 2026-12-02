# Lead prepares the first code step of a project

Plan: `docs/plan/phase-5/README.md`, item N18; source: market-brain task #1038 of 2026-12-02, where Builder's question about a database driver went to the owner. Runs on the owner's Mac stable instance, on a tag that holds N18, in the sandbox channel.

1. Post a task of two steps in a sandbox project whose spec leaves a library choice open (for example "Сделай два шага: сохранение отчётов в Postgres, потом экспорт в CSV").
2. Approve the spec with two tasks; let Builder start the first one.
3. Read the task with `nightshift status --task <id>`.

4. In a sandbox project whose `mise.toml` pins no language, post "Добавь сервис на Go с проверкой здоровья и CI".

Expect: when Builder stops with `needs_research`, the timeline shows `research.requested` and a Lead job, not `escalated`; Lead's next card is a spec with one task; after Approve the second task is still the only sibling. For step 4, Lead's first card asks for the toolchain pin and the CI change as the owner's separate pull request before any Builder work, and no spec gives Builder `Makefile`, `mise.toml` or `.github/`. Not proven on fakes: whether a real Lead decides the library itself and follows the protected-path note.

Status: pending
