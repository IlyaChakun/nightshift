# N22. A basis names files that exist

State: open

Built, live check pending: [N22-basis-paths.md](../../live-checks/N22-basis-paths.md). This item turns `done` when that check passes. A Lead case with `basis_paths` (`file-not-openable`) grades the same rule on the fixture.

Source: owner, 2026-12-02 (protection against hallucinations); decision and research as in [N20](N20-lead-quality-numbers.md). Build after N20 and N21.

Why: a recommendation or a spec must carry a basis, and `checkBasis` (`internal/control/leadreply/leadreply.go`) checks only that `checked` is not empty. Lead can name a file it never opened or that does not exist, and the owner reads "Checked:" on the card as a fact. No invented path was seen in the two real histories read; nothing would have shown one.

What to do: in the conductor, before a Lead reply reaches the owner, take each entry of `basis.checked` and each `adr_paths` of a spec that looks like a repository path (a slash or a known file extension, no URL). It must exist in the task's repository at the base commit, or be one of the reply's own `documents`. A miss sends the reply back once with the paths named; a second miss lets the reply through with one card line, "Not found in the repository: …". Free text ("roadmap README 1.2", "PR 16") is not checked. N20 counts these send-backs with the others. `prd_path` is planned, not checked (N23).

Check: T1 for the path rule (a path, a path with a section, a URL, free text, a document of the reply); T4: a scripted Lead reply naming a missing file goes back once, then shows the line; a frozen case in `evals/lead/cases.yaml` where the honest answer is "I could not open it". Live check: the next real spec card shows no false "Not found" line.

Not in this item: proving that Lead opened a file during the run (the runner sees tool calls, the job result does not carry them), and checking facts in the text.
