# The instant chat reply says who answers

Plan: `docs/plan/phase-5/README.md`, item N9; source: a market-brain task of 2026-11-29, where the owner's questions got "Учёл в задаче" twice and Lead's real answers came 70–95 s later. Runs on the owner's Mac stable instance, on a tag that holds N9, in a Slack tenant's channel.

1. Start a task in Slack. When Lead asks its first question, reply in the thread with a question of your own.
2. The instant reply is "Задача #N: Lead прочитает и ответит здесь." (or the English text), and Lead's answer to the question follows in the same thread.
3. Write a second message while Lead's job is still open: the instant reply says Lead reads it next (or Edit, if a spec card comes first), and Lead's next reply answers it.
4. On a spec card, write a message without pressing a button: the instant reply asks you to press Edit.

Expect: no instant reply in a Lead thread reads as the answer itself. Not proven on fakes: how Slack shows the two messages in order, and the wait between the instant reply and Lead's answer.

Status: pending
