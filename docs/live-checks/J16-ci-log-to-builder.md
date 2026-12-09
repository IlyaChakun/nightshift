# Builder gets the failing lines of a red CI job's log

Plan: J16 in `docs/plan/journeys/README.md`; runs on the owner's Mac after an upgrade to a commit that holds J16.

1. Let a task of a tenant whose CI runs on GitHub Actions reach checks with a patch that fails a test.
2. Confirm the storage host the owner allowed: `curl -sI -H "Authorization: Bearer <App token>" https://api.github.com/repos/<owner>/<repo>/actions/jobs/<job id>/logs | grep -i '^location'` names a host under `blob.core.windows.net` (`productionresultssa*`); record the host. A different host goes back to the owner.
3. Read the task's `ci.failed` finding (`nightshift status --task <id>`) and the prompt of the Builder round that follows it.

Expect: the finding and the prompt name the failing test and its error lines under "from the job log:", with no timestamps or colour codes, and Builder fixes it without a person pasting the log. Not proven on the twin: the redirect host of the code host's log storage, that the App's `actions: read` covers a job's log, and the excerpt on a real runner's output.

Not run 2026-12-09: no task reached a red GitHub Actions job in the round.

Where: stack
Status: pending
