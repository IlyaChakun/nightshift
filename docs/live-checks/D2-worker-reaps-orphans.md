# The worker reaps orphaned processes

Plan: D2 in `docs/plan/mvp-followups/README.md` (the factory works on its own repository); source: task 1071 of 2026-12-04, which escalated after three Builder rounds because the project's own checks failed in the worker (`/mnt/project-files/1071-verify.md`, the Mac thread's report). Runs on the owner's Mac stable instance, on a tag that holds `init: true` on the `worker` and `toolchain` services.

1. `docker inspect $(scripts/stable.sh compose ps -q worker toolchain) --format '{{.Name}} {{.HostConfig.Init}}'`.
2. In the worker as uid 20001, on a clean checkout of the running tag, run the project's `verify` command three times in a row; after each, read `cat /sys/fs/cgroup/pids.current` and count zombies with `grep -ls '^State:[[:space:]]*Z' /proc/[0-9]*/status | wc -l`.
3. At the next stable switch, read the output of `scripts/stable.sh up <tag>`: the drain signal now reaches the worker through the init.
4. Press Continue on task 1071 (or queue a small code task on the factory's own tenant) and follow it with `nightshift status --task <id>`.

Expect: step 1 prints `true` for both; in step 2 every run passes, `TestSupervisorStopsALoopingRunAndItsChildren` included, no zombie stays and `pids.current` returns to its idle level (it was 619 of 2048 after one run without an init); step 3 shows "draining the worker" and then "is stopped" with a `worker drained` log line, as in [`B1-drained-switch.md`](B1-drained-switch.md); in step 4 the task leaves `building` with a pull request instead of `verify.failed`. Not proven in CI: the size of the pile on a real repository; the `stack` job only checks that one orphan is reaped.

Where: stack
Status: passed 2026-12-04 on `factory-stable-2026-12-04.3` (c581684): `HostConfig.Init` is true for the worker and the toolchain and PID 1 in the worker is `docker-init`; three verify runs and one uncached `go test -count=1 ./...` as uid 20001 passed, `TestSupervisorStopsALoopingRunAndItsChildren` included, each leaving `pids.current` 11 and 0 zombies; the switch printed "draining the worker" and "is stopped" (the Mac thread's result file, read by the validation thread; raw output `~/nightshift-evals/2026-12-04/D2.txt` on the Mac, not read). Step 4: Continue on task 1071 at 14:17:53 UTC opened pull request #659 at 14:19:14, its CI was green at 14:22:27 and the Verifier passed it at 14:23:17 (the task's timeline through the door). Not seen: the old worker's `worker drained` log line, which went with its container.
