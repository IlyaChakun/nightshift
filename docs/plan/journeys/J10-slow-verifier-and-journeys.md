# Find why Verifier and the journeys take so long

State: proposed

Source: the Mac upgrade of 2026-12-02 (commit c4d114e), by the Mac thread's account, not read here: Verifier took 4 to 6 minutes per task and each journey 7 to 13 minutes from idea to rest. Allowed by `focus.md` as a defect of a real run: the upgrade keeps the stable worker paused for the whole journey step, so the factory takes no task meanwhile.

## What to do

Measure first: for the journey tasks of the next upgrade, read each job's queue wait and run time from `task_timeline` and split Verifier's time into model turns, tool calls and checks it reruns. Then fix the largest part in a small PR, or record in `docs/decisions.md` why the time is fair. Never cut a check to save time.

## How to check

The durations come from the timeline timestamps of two upgrades, one before and one after the fix, written into this file.
