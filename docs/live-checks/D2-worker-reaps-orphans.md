# The worker reaps orphaned processes

Plan: D2 in `docs/plan/mvp-followups/README.md` (the factory works on its own repository); source: task 1071 of 2026-12-04, which escalated after three Builder rounds because the project's own checks failed in the worker (`/mnt/project-files/1071-verify.md`, the Mac thread's report). Runs on the owner's Mac stable instance, on a tag that holds `init: true` on the `worker` and `toolchain` services.

1. `docker inspect $(scripts/stable.sh compose ps -q worker toolchain) --format '{{.Name}} {{.HostConfig.Init}}'`.
2. In the worker as uid 20001, on a clean checkout of the running tag, run the project's `verify` command three times in a row; after each, read `cat /sys/fs/cgroup/pids.current` and count zombies with `grep -ls '^State:[[:space:]]*Z' /proc/[0-9]*/status | wc -l`.
3. At the next stable switch, read the output of `scripts/stable.sh up <tag>`: the drain signal now reaches the worker through the init.
4. Press Continue on task 1071 (or queue a small code task on the factory's own tenant) and follow it with `nightshift status --task <id>`.

Expect: step 1 prints `true` for both; in step 2 every run passes, `TestSupervisorStopsALoopingRunAndItsChildren` included, no zombie stays and `pids.current` returns to its idle level (it was 619 of 2048 after one run without an init); step 3 shows "draining the worker" and then "is stopped" with a `worker drained` log line, as in [`B1-drained-switch.md`](B1-drained-switch.md); in step 4 the task leaves `building` with a pull request instead of `verify.failed`. Not proven in CI: the size of the pile on a real repository; the `stack` job only checks that one orphan is reaped.

Where: stack
Status: pending
