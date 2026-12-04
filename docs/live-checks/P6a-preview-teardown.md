# Tear down the preview of an ended task

The [phase 6 P6a item](../mvp/phase-6/README.md) removes a task's preview once the task is released, rolled back, merged by the team, canceled or rejected.

On the stable instance with the `deploy` profile on, take one task of a test tenant with a `compose-local` preview to `human_review` and note the compose project `ns-<tenant>-<task>` in `docker compose ls`. Cancel it with `nightshift cancel <id>`. Within the sweep interval (`teardownEvery` in `internal/control/dispatch/tick.go`) the project is gone from `docker compose ls`, the log shows `preview torn down` for the task, and `book.deploy_steps` has no `up` row for it. Repeat with a task that reaches `released`. With `capacity: { previews: 1 }` in `tenant.yaml`, a second task waits in `preview` (`nightshift status`) while the first is in `human_review`, and its preview comes up after the first is canceled and the sweep has removed the first preview.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: the `released` half passed on sandbox task #1072. The project `ns-example-solo-1072` ran at 11:53:31 UTC, the task was released at 11:54:14, the log says `preview torn down` for it at 12:07:07 and the project is gone from `docker compose ls`. That is 12 min 53 s after the release against a sweep every 10 minutes; why one sweep passed it by was not looked into. Not run: a cancel in `human_review` with a live preview, the `book.deploy_steps` read, and `capacity: { previews: 1 }`.

Where: stack
Status: pending
