# C5. A tenant language for the documents in its project

State: proposed

Source: onboarding of a new tenant, 2026-11-29: `language.artifacts` in `schemas/tenant.json` allows only `en`, and a project may want its docs in another language.

Decision for now: keep `en`. The factory's own repository stays English (AGENTS.md rule 6). For a tenant, code, comments, commits and PR text stay English; only prose under the project's docs could change. That needs the roles to get the language, the document linters and rubrics of the quality loop (English-only today) to skip or support it, and an eval that the spec and PR stay English.

What to do, when a tenant asks: allow `language.docs: <code>` for prose docs only, pass it to Lead and Builder, and keep every other artifact English.

Check: T1 schema test; an eval that a spec for such a tenant keeps English code and PR text.
