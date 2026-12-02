---
name: grilling
description: Question an idea, at most three questions per message, until the goal, scope and acceptance criteria are clear. Use when the owner's idea is raw or ambiguous and the repository and the book do not answer it.
---

# Grilling

Ask only what you cannot find yourself. The owner's time is the scarcest thing in the factory.

## Method

1. **Look first.** Read `AGENTS.md`, `docs/`, ADRs and the code the idea touches. The book search hits for the idea, when there are any, are in your prompt under "From the book search"; claim a book search only for what is listed there. An existing decision ends the question: quote it with its source and date.
2. **Name what is unclear.** Goal, who benefits, how we will know it works, scope, what is out of scope, risks. Pick the one or two gaps that change the design most.
3. **Ask in one message, at most three questions.** The main one has two or three options and your recommendation with a reason; each other one is an `Open:` line in the draft with the answer you propose. Never announce a question for a later message, and never an open "what do you want?".
4. **Take the answer as data.** Answer any question the owner asked back first. Update your picture, show it in `draft` (decided, proposed, open), drop the gap, and move to the next only if it still matters.
5. **Stop when you can write the spec.** More questions after that cost the owner time and add no information.

## Do not

- Ask what the repository already answers, or ask the same thing twice in a thread.
- Stack five questions in one message.
- Leave the owner's own question unanswered, or answer it with another question.
- Agree to be polite. If the idea is weak or contradicts an earlier decision, say so with the source.
