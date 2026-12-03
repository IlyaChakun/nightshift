# The upgrade check passes inside the check tenant's quiet hours

Plan item V1 of `docs/plan/mvp-validation/`; source: `deploy/upgrade.sh` (`copy_config`), `docs/runbook/stable.md` (upgrade).

Failed run, 2026-11-29 08:45 UTC, by the Mac thread's account (not read here): `deploy/upgrade.sh` stopped with "sandbox task #72 is still in 'merging' after 600s"; the check tenant's quiet hours (22:00-09:00 UTC) held the release, as they should. Fix: the development stack mounts a copy of `deploy/config` in which the check tenant has `schedule.releases_in_quiet_hours: true`; the owner's file and the stable instance are unchanged.

Run on the Mac, inside the check tenant's quiet hours: copy the check tenant's `tenant.yaml` aside, then `deploy/upgrade.sh --check-only`.

Expected:

- the log line `upgrade: check tenant example-solo may release in quiet hours on the development stack only`;
- the sandbox task reaches `released` and the check ends green;
- `git diff --no-index` of the copy and the owner's `tenant.yaml` shows nothing.

`TestTheCheckTenantMayReleaseInQuietHoursOnTheDevelopmentStackOnly` covers eleven schedule forms and a symlinked `deploy/config` on stand-ins.

Where: stack
Status: pending
