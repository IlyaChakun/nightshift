# J7. Journeys on recorded real outputs run on every pull request

State: proposed

Source: the owner, 2026-12-02 ("сделать так, чтобы тесты реально показывали проблему"), after the overbuilt audit of that day (`docs/live-checks/`: 36 of 49 checks pending) and the Mac upgrade where both journey defects showed only live. Unit and scenario tests feed the gates hand-written agent results; real models answer differently (N17: 7 of 11 Lead jobs of task 1037 bounced on gates that passed every test). Live journeys cost model tokens and run only before an upgrade (rule of this stream), 7–13 min each by the coordinator's account (not checked here).

What to do:

1. `nightshift eval journeys --record DIR` writes each journey task of the sandbox tenant as a scenario file: its owner messages and decisions as chat steps, each job's validated result and patch as an `agent` step for the `fake` harness. The sandbox is synthetic, so no tenant data enters the repository (rule of this stream); the recorder still masks secrets with `internal/control/mask`.
2. The newest recording of each journey goes to `testdata/journeys/recorded/` in the upgrade's follow-up PR.
3. A T4 test replays every recording through the scenario rig (real Postgres, real doors, conductor, gates and coverage check, the GitHub twin) and judges the history with `journey.Check`. It fails when a code change makes a real answer bounce, a move stall or a question go unanswered.

Check: the test fails on a branch that reverts N17's tolerance (#546) with a recording that holds a 26-word `understood`, and passes on `main`; its time in CI is recorded here.

Limit: a recording proves the code against yesterday's answers. A change to a role prompt or rule still needs a live run (J8).
