# N19. Lead asks its questions together and writes documents to the rules

State: open

Progress: built (both parts), live check pending ([`N19-lead-asks-together.md`](../../live-checks/N19-lead-asks-together.md)).

Source: the market-brain run of 2026-12-02 (`docs/plan/focus.md`: a defect seen in a real tenant run). Lead asked one question per turn and announced the next ("I'll ask about the CI tile next"), which cost the owner an extra round trip twice; the tenant's `how-we-work.md` allows three questions at a time. Lead's first ADRs had no front matter and went back once through doc-lint, because the rules live in `templates/adr.md`, which is not in Lead's checkout.

What to do:

- Lead asks at most three questions in one message: the main one with options on the card, the others as `Open:` lines of the draft with a proposed answer; it never announces a question for later (`roles/lead.md`, skills `grilling` and `challenge`, design section 6 and `docs/design/03-execution.md`). No schema change: a reply still carries one set of options.
- `roles/lead.md` states the doc-lint rules of an ADR and a PRD; `TestLeadRoleStatesTheDocRules` fails when `check.DefaultDocKinds` and the role disagree.

Check: T1 above. Live: one sandbox task that needs two answers.
