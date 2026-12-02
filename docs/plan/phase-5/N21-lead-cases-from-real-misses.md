# N21. Real Lead misses become graded cases, run on every Lead change

State: open

Built: steps 1, 2, 3 and 5 (`spec_has` and `spec_lacks`, four cases, the dependency-group rule in `to-spec`, the `finish-task` rule). Open: step 4, the live run on a real Lead. The live row is in [N21-lead-cases.md](../../live-checks/N21-lead-cases.md).

Source: owner, 2026-12-02; decision and research as in [N20](N20-lead-quality-numbers.md). Design section 20 already asks for it: a changed role prompt runs that role's E1 cases (`evals/selection.yaml`).

Why: `roles/lead.md` says each rule has a frozen case, "so they are measured, not trusted". Today `nightshift eval run --role lead` grades the form, `expect`, `keep` and `drop`, prints the `must` lines for a reader, and no run is recorded for the Lead changes of 2026-12-02. The five real misses on market-brain have no case.

What to do, in this order (two pull requests if over 400 lines):

1. **Grade the spec in code.** A case may list `spec_has` and `spec_lacks`: texts or patterns that the spec (tasks, criteria, `adr_paths`, documents) must or must not carry. No model judge.
2. **Cases from the real misses**, rewritten for the synthetic project in `evals/lead/repo/` (no tenant name, text or path):
   - a task that needs a protected file: the spec keeps protected paths out of every task and names the diff for the owner;
   - a task that needs new dependencies in two ecosystems: `adr_paths` holds a record for each group before Builder starts;
   - a criterion that names documents: every one is in `documents` or `adr_paths`;
   - a multi-turn case where the owner changes who merges: the next spec carries no stale line.
   The synthetic project gets the files these need (a protected list, a tool pin).
3. **Fix what the new cases show**, starting with the dependency groups: `roles/lead.md` or the skill `to-spec` says to list every dependency group of the spec, not only the one Builder asked about.
4. **Run and record.** After a merge that `nightshift eval select` maps to Lead, the session that runs live checks on the owner's machine runs the Lead cases on the new and the previous checkout and adds one row to `docs/live-checks/N21-lead-cases.md`: date, commit, passed of total, cases that got worse. A case that got worse is fixed or the change is reverted. The raw replies stay outside the repository.
5. **The rule that keeps it alive**, in the skill `finish-task`: a pull request that fixes a Lead miss seen in a real run adds its case.

Check: T1 for `spec_has` and `spec_lacks` on the reference replies (`lead_cases_test.go` replays them without a model); the live row for the commit that lands this item, with the baseline row for the commit before it.

Not in this item: a model judge for the `must` lines, runs in CI (the subscription rule forbids it), cases for Builder or Verifier.
