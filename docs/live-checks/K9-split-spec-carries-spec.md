# Every task of a split spec carries the spec

Plan: `docs/plan/knowledge/README.md`, item K9; source: reading task 1038's code path on 2026-12-02. Runs on the owner's Mac stable instance, on a tag that holds K9, in the sandbox channel.

1. Post a task of two independent steps (for example "Сделай два шага: экспорт отчёта в CSV и кнопка экспорта").
2. Approve the spec with two tasks; let both Builders start.
3. Read the second task's Builder prompt from the book: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT payload->>'prompt' FROM book.jobs WHERE task_id = <id> AND role = 'builder' ORDER BY id"`.

Expect: the second task's Builder prompt starts the spec with "This change is T-2, one of the 2 tasks", holds the spec's goal and criteria, and marks "T-2 (this task)" in the task list; its Verifier prompt names T-2 and the goal, not the criteria. Not proven on fakes: whether a real Builder keeps to its own task with the whole spec in view.

Where: model
Status: pending
