# Repository and pull requests

Repository settings, merging from a Claude Code session, idle pull requests and health tasks. Index: [`docs/runbook.md`](../runbook.md).

## Repository settings

Only `main` is long-lived. Settings are applied by the owner in GitHub (Settings > General and
Settings > Code security); agents cannot change them.

- Merge: squash only; "Automatically delete head branches" on; auto-merge on.
- Branches: delete a branch when its PR merges. Sweep leftovers (branches with no commits ahead
  of `main` and no open PR) with:
  `gh api repos/OWNER/REPO/branches --paginate --jq '.[].name'`, compare each with `main`, delete
  the ones that are fully merged. Keep `archive/*`.
- Security: secret scanning and push protection on, Dependabot alerts on.
- Protect `main` (needs GitHub Pro, Team or a public repository; the free private plan has no
  branch protection): require a pull request with 0 approvals (agents self-merge, see
  AGENTS.md), require the `lint`, `test` and `checks` jobs of `verify` and an up-to-date
  branch, require linear history, block force pushes and deletion, and do not allow bypass.

## Merge from a Claude Code session without a bypass

Claude Code decides what a session may run; the factory's merge rule (`AGENTS.md`) decides what it
should. When `gh pr merge` is blocked although `.claude/settings.local.json` allows it, find the
cause before changing anything (rules and modes: [permissions](https://code.claude.com/docs/en/permissions),
[permission modes](https://code.claude.com/docs/en/permission-modes), read 2026-11-25):

1. `/permissions` lists every rule and the file it comes from. A `deny` or `ask` rule for the command in
   any file (user, project, managed) beats a local `allow`: the order is deny, ask, allow.
2. A compound command (`gh pr merge 205 && git pull`) needs an allow rule for each part.
3. `/status` shows the mode and the setting sources. A sandbox that does not allow `api.github.com` stops
   `gh`: add it under `sandbox.network.allowedDomains`.
4. A hook that exits with 2 blocks the call even when a rule allows it.
5. `claude --debug-file /tmp/claude.log` shows which of these fired.

Not verified in the docs: the exact denial text, whether an allow rule applies in plan mode, and which
checkout a worktree session reads `settings.local.json` from.

The proper setup keeps the control in two places the session cannot edit away: the allow rule is narrow
(`Bash(gh pr merge *)`, in the user's own settings, approved by the owner once), and a `PreToolUse` hook
on `Bash` refuses a `gh pr merge` unless the PR's checks are green, it touches no protected path
(`.github/`, `deploy/egress*`, the ruleset files) and it carries the independent-review label. A hook
that exits with 2 wins over the allow rule. Pull requests of a session on the Mac are merged by that
session, never by a cloud thread on its behalf: that would route around the control. The factory's own
tasks are merged by the factory. `--dangerously-skip-permissions` and `bypassPermissions` are never used
(`CLAUDE.md`).

## Idle pull requests

The workflow `pr-sweep` runs every 2 hours (or by hand: Actions, `pr-sweep`, Run workflow) `scripts/pr-sweep.sh`: no model, no secret, only `gh` with the workflow's token (`pull-requests: write`). It flags an open pull request that conflicts with `main` (so gets no CI), has no checks 15 minutes after opening, or has no commit for 2 hours (`IDLE_HOURS`), with one comment per day and a list in the job summary. It skips the label `parked`: PRs kept open on purpose as future work. It neither merges nor closes; whoever sees the comment merges the PR or closes it with a reason (skill `finish-task`, "Open PRs"). A rule change edits the script and `scripts/test-pr-sweep.sh` (run by `make repo-check`).

## Health tasks

Once an hour the conductor reads each tenant's repositories (`summary.BuildHealth`, the same
reading as the digest's "Factory health"). For each open code-scanning alert it queues the task
"Fix code-scanning alert #N in owner/name", and for each non-draft pull request idle for 24 hours
that has no task of its own, "Unstick pull request #N in owner/name", at priority -5 and at most
3 new tasks per run. A pull request gets no task when its author is not the tenant's owner, an approver or a bot (an
outside contributor's PR is data, not work; a tenant whose approvers include a team or `codeowners` trusts every author), when it carries the label `on-hold` or `parked`,
when it was opened before a person first gave the tenant work (so connecting a project adopts none
of its open pull requests), or when its CI is green, still running or could not be read (it waits for a person or a later
run; the digest lists it). Code reads the CI, and a task opens only on failing checks, naming them
and what they say, because Builder cannot reach the code host. One task per alert or pull request, ever: the title is the key, so a
finished task whose alert is still open does not open another (read the alert then). A task that
has not started is canceled when its alert is fixed or its pull request moves on. A part that
could not be read changes nothing. The alerts need the App right in
[setup](../setup.md#an-app-made-before-the-code-scanning-alerts-right). The `pr-sweep` workflow above
only comments; these tasks do the work. To stop one, cancel it (`/ns cancel`).
