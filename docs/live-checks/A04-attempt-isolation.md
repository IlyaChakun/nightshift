# Attempt-scoped worker state

- What. [A04](../plan/tenants/A04-attempt-isolation.md) stops an attempt whose lease is lost and gives each attempt its own checkout and patch directory. Source: [audit #335](https://github.com/IlyaChakun/nightshift/pull/335).
- Run. On the stable instance, start a Builder job and stop the `nightshift` service for longer than one lease while the turn runs, then start it again. Watch the worker log and `/work`, then let the requeued job finish.
- Expect. The worker logs the lost lease and stops the turn. The requeued attempt uses a new `/work/<tenant>/<task>-<attempt>` directory, its patch is under `/artifacts/<job>/<attempt>/`, and the task advances with that patch. After a worker restart no old checkout remains in `/work`.
Where: ci
Status: passed 2026-12-03 in CI (job `stack`, checks A04, PR #602): with a 15 s lease and 5 s heartbeat the service was killed while a 40 s Builder turn ran; the worker logged the lost lease and stopped the turn, the service came back, the requeued job ran as attempt 2, the task reached `released`, and `/artifacts/<job>/` holds one attempt directory with the patch. Not covered: the `/work/<tenant>/<task>-<attempt>` directory name and that no old checkout remains after a worker restart (Mac, stays a manual step).
