# Two tenants on one worker

The [tenants M3 item](../plan/tenants/README.md) gives each attempt its own checkout and a short `TMPDIR` (`/tmp/ns-<attempt>`), removes both after the job, and removes the agent's other files in the worker's shared `/tmp`. Checked on the runner's tests only (`TestEachJobHasItsOwnTmpdirThatGoesWithIt`, `TestTheAgentsFilesInTheSharedTmpGoWithTheWorkersCapabilities`).

On the stable instance with two tenants (the sandbox `example-solo` and a second one from `nightshift setup`):

1. Queue one small task in each tenant; both reach a pull request.
2. During a Builder job: `docker compose exec worker ls -la /tmp`: one `ns-<attempt>` directory of uid 20001, mode `drwx------`.
3. After both jobs: `docker compose exec worker find /tmp -mindepth 1 -maxdepth 1 -user 20001`: no output.
4. `docker compose logs worker | grep -E "TMPDIR not removed|shared tmp"`: no line.

Not covered: one uid for both tenants (plan M3b), toolchain data the agent can write (plan M3c), and agent processes that outlive a job or files in the toolchain service's `/tmp` (plan M3e); a job can still read another tenant's HOME while it runs.

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: steps 2 to 4 passed on one tenant, the sandbox tasks #1072 and #1073. During a job `/tmp` held one `ns-<attempt>` directory with mode `drwx------`; after the jobs the `find` of step 3 printed nothing and the log had neither line of step 4. Not run: step 1, two tenants at the same time.

Where: stack
Status: pending
