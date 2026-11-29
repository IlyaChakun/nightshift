# Runbook

Operational procedures for a Nightshift instance, one file per topic under `docs/runbook/`. Install first with [`setup.md`](setup.md); every secret file is in [`secrets.md`](secrets.md).

## Run an instance

[`runbook/run.md`](runbook/run.md): Start, stop and operate one instance: the conductor, chat without Slack, the remote door and the doctor.

- [Start and stop](runbook/run.md#start-and-stop)
- [The conductor](runbook/run.md#the-conductor)
- [Answer without Slack](runbook/run.md#answer-without-slack)
- [Remote door through ngrok](runbook/run.md#remote-door-through-ngrok)
- [Check the setup with doctor](runbook/run.md#check-the-setup-with-doctor)

[`runbook/connectors.md`](runbook/connectors.md): Connect claude.ai and Codex to one tenant through the remote door.

## Projects

[`runbook/projects.md`](runbook/projects.md): Connect projects, run their previews and releases, and give them skills, packs and knowledge.

- [Connect a project](runbook/projects.md#connect-a-project)
- [Previews and releases on this machine](runbook/projects.md#previews-and-releases-on-this-machine)
- [Several projects on one instance](runbook/projects.md#several-projects-on-one-instance)
- [Vendor an external skill](runbook/projects.md#vendor-an-external-skill)
- [A language the factory has no pack for](runbook/projects.md#a-language-the-factory-has-no-pack-for)
- [Knowledge search](runbook/projects.md#knowledge-search)

## Models and agent runs

[`runbook/models.md`](runbook/models.md): Pick models, give harness credentials, share the model limit and stop a runaway run.

- [Choose a role's model and effort](runbook/models.md#choose-a-roles-model-and-effort)
- [Harness credentials](runbook/models.md#harness-credentials)
- [Who uses the model limit](runbook/models.md#who-uses-the-model-limit)
- [Stop a runaway agent run](runbook/models.md#stop-a-runaway-agent-run)

## Backups and secrets

[`runbook/backup-and-secrets.md`](runbook/backup-and-secrets.md): Back up and restore the book, drill the backups and the isolation, and rotate secrets.

- [Back up and restore the book](runbook/backup-and-secrets.md#back-up-and-restore-the-book)
- [Drill: do the backups and the isolation really work](runbook/backup-and-secrets.md#drill-do-the-backups-and-the-isolation-really-work)
- [Rotate secrets](runbook/backup-and-secrets.md#rotate-secrets)

## Stable instance and upgrades

[`runbook/stable.md`](runbook/stable.md): Run the pinned stable instance next to development, upgrade it and take the emergency path.

- [Stable instance](runbook/stable.md#stable-instance)
- [Upgrade the factory](runbook/stable.md#upgrade-the-factory)
- [Emergency path](runbook/stable.md#emergency-path)

## Repository and pull requests

[`runbook/repository.md`](runbook/repository.md): Repository settings, merging from a Claude Code session, idle pull requests and health tasks.

- [Repository settings](runbook/repository.md#repository-settings)
- [Merge from a Claude Code session without a bypass](runbook/repository.md#merge-from-a-claude-code-session-without-a-bypass)
- [Idle pull requests](runbook/repository.md#idle-pull-requests)
- [Health tasks](runbook/repository.md#health-tasks)

## Diagnose and troubleshoot

[`runbook/troubleshooting.md`](runbook/troubleshooting.md): Read a task's history, watch the obs profile, and fix the worker image, modules, tools and mirrors.

- [Read a task's history](runbook/troubleshooting.md#read-a-tasks-history)
- [Observability (obs profile)](runbook/troubleshooting.md#observability-obs-profile)
- [The worker image (Debian, mise)](runbook/troubleshooting.md#the-worker-image-debian-mise)
- [Go modules fail to download](runbook/troubleshooting.md#go-modules-fail-to-download)
- [A project's tools fail to install](runbook/troubleshooting.md#a-projects-tools-fail-to-install)
- [Copies of repository mirrors](runbook/troubleshooting.md#copies-of-repository-mirrors)
