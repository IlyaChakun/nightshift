# Lead asks its questions together and writes documents to the rules

Plan: `docs/plan/phase-5/README.md`, item N19; source: the market-brain run of 2026-12-02. Runs on the owner's Mac stable instance, on a tag that holds N19, in the sandbox channel.

1. Post a task that needs two answers before a spec, for example "Добавь экспорт отчёта в CSV и PDF; не знаю, нужен ли PDF и кто его скачивает".
2. Post a task that needs a new library, so Lead runs `build-vs-buy` and returns an ADR.
3. Read both with `nightshift status --task <id>`.

Expect: the first Lead card asks both things at once (the main question with options, the other as an `Open:` line with a proposed answer) and announces no later question; the second task's ADR passes doc-lint on Lead's first spec turn (no `lead.rejected` with `doc_findings`). Not proven on fakes: whether a real Lead follows the role text.

Status: pending
