# Two tenants on one worker

The [tenants M3 item](../plan/tenants/README.md) gives each attempt its own checkout and `TMPDIR` beside it, removes both after the job, and removes the agent's files in the worker's shared `/tmp`. Checked on the runner's tests only (`TestEachJobHasItsOwnTmpdirThatGoesWithIt`, `TestTheAgentsFilesInTheSharedTmpGoWithTheWorkersCapabilities`).

On the stable instance with two tenants (the sandbox `example-solo` and a second one from `nightshift setup`):

1. Queue one small task in each tenant; both reach a pull request.
2. During a Builder job: `docker compose exec worker sh -c 'ls -la /work/*/'`: the job's checkout `<task>-<attempt>` and `tmp-<task>-<attempt>` beside it, mode `drwx------` for the `tmp-` one.
3. After both jobs: `docker compose exec worker sh -c 'ls -A /work/*/ /tmp'`: no `tmp-` directory, nothing owned by uid 20001 in `/tmp`.
4. `docker compose logs worker | grep -E "TMPDIR not removed|shared tmp"`: no line.

Not covered: one uid for both tenants (plan M3b) and toolchain data the agent can write (plan M3c); a job can still read another tenant's HOME while it runs.

Status: pending
