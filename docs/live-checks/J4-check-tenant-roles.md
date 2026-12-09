# The check tenant has every role, and a missing role stops a task at once

Plan: `docs/plan/journeys/README.md`, item J4; source: the Mac upgrade of 2026-12-02, where the check tenant had no Lead provider and journey task #86 waited in `idea` until it was canceled. Runs on the owner's Mac, with `deploy/upgrade.sh` of a commit that holds J4.

1. Copy the check tenant's `tenant.yaml` aside, remove `lead` from its `providers`, and run `deploy/upgrade.sh --check-only`. Put the file back.
2. On the development stack, give the sandbox tenant no lead provider and post a task in its Slack channel (a chat idea; `nightshift task add` queues straight for Builder and skips Lead). Put the provider back afterwards.
3. Read it with `nightshift status --task <id>`.

Expect: step 1 stops before the stable worker pauses, with "names no lead provider" and the list `lead builder verifier`; step 2 ends `canceled` within a tick or two, with a `lead.unavailable` event and a card in the thread that names the reason. Not proven on fakes: the message on the Mac's real config and a card in Slack.

Run 2026-12-03, by the Mac thread's account on `factory-stable-2026-12-03` (02b6283), not read from here (no evidence path reported): step 1 passed. Not run: steps 2 and 3 (a Slack idea on a tenant without Lead).

Not run 2026-12-09: step 2 needs a development stack started by hand without Lead; the sandbox tenant uses the inbox chat adapter.

Where: outside
Status: pending
