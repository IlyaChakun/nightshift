---
status: accepted
date: 2026-12-02
---

# A planned step is specified once

## Context and Problem Statement

Every task goes through the same intake: Lead questions the owner, writes a spec, and code checks the reply's length and that the spec carries every number and name of the owner's message (design section 6). That fits a raw idea. It does not fit a step the owner already planned and merged as a card in the project's plan: task 1038 on a real tenant spent 11 Lead jobs, 6 of them rejected by those checks, before Builder started, for a step whose card already held the goal and the criteria (`docs/research/harness-value.md`). The owner wants the factory to run without clicks on well-planned tasks and to keep the dialogue for the rest.

## Considered Options

- Card mode: a plan card that passes a code check is the source of the spec; Lead runs once
- Softer checks for every task, no separate path
- No Lead for a planned step: code builds the spec from the card
- Keep one intake for everything

## Decision Outcome

Chosen option: "Card mode", because it removes the repeated work where the plan already answers the questions, and keeps one model pass that reads the repository before code is written.

- **Plan card.** A section of a file in the project repository on the base commit, in a place `project.yaml` names. Code checks it: a goal, at least one acceptance criterion, what is out of scope, how to check the result. A task is planned when the owner's request names exactly one card and the card passes. Anything else takes the usual intake.
- **One Lead job.** Lead fills the spec from the card and adds nothing the card does not say. It may stop with a question only when the card contradicts the repository or leaves a required spec field open; such a task returns to the usual intake.
- **Checks.** The check of the owner's message against the spec is replaced by a check of the card against the spec: every criterion of the card is in the spec. The reply length limits apply to questions only. Document checks, protected paths, hidden scenarios and every gate after the spec stay as they are.
- **Approval.** The spec card names its plan card. A tenant setting, off by default, lets a planned spec start without the Approve click. It is `review.planned_autostart` in `tenant.yaml`, a file only the owner puts in place (a session proposes a change beside it), and the schema refuses it for `team`. It applies only to a task's first spec, with no owner word after the cards and no warning on the card, and only when the plan files are protected paths, so the factory cannot have merged a card itself. Each start is a book event by `system:plan-card`. Merge follows the tenant's review mode in every case.
- **Intent line.** Every pull request the factory opens starts with one line, `Intent:`, taken by code from the spec's goal, so a reader sees why the change exists before what changed. This holds for every task, planned or not.

### Consequences

- Good: a planned step costs one Lead job instead of a dialogue; the autonomy the owner asked for is tied to the quality of the plan, which code can check.
- Good: the owner's approval of the card, given when the plan was merged, is used once instead of asked again.
- Bad: a second intake path to test and to explain. The card check and the card coverage check are new gates and can reject for wrong reasons, as the reply checks did; they are replayed on real cards before they block anything.
- Bad: a weak card that passes the check reaches Builder with less questioning. The setting that skips Approve is therefore off by default and per tenant.
- The design changes with the code: sections 6 and 11, and `schemas/project.json` for the place of the cards.

## Pros and Cons of the Options

### Softer checks for every task

- Good: no new path; already under way for the reply checks (plan item N17).
- Bad: Lead still questions and rewrites what the card states; the number of jobs falls, the repeated work stays.

### No Lead for a planned step

- Good: the cheapest: no model before Builder.
- Bad: a card does not split work into tasks, write hidden scenarios or notice that it contradicts the repository; the first check of the plan against the code would be Builder's failure.

### Keep one intake for everything

- Good: nothing to build.
- Bad: the measured waste stays, and the first real tenant plans its work as cards.
