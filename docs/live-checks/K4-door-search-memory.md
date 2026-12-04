# Search and memory reach a claude.ai project, one tenant only

Plan: `docs/plan/knowledge/README.md`, item K4; design section 13 and the remote door in `docs/design/01-experience.md`. Runs on the owner's Mac stable instance, on a tag that holds K3 and K4, with the remote door of two tenants open.

1. In the owner's claude.ai project with the market-brain connector, ask: "search Nightshift for <words of task 1037's pull request title>".
2. Ask the same connector for `memory`.
3. In the project with the factory's own connector, ask the same search.
4. Count the calls: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT tenant, kind, actor, payload->>'words' FROM book.events WHERE kind IN ('door_searched', 'door_memory_read') ORDER BY id DESC LIMIT 5"`.

Expect: step 1 lists `task_outcome` of `task:1037` with a quote and `unverified: false`; step 2 the market-brain memory page as `/ns memory` shows it; step 3 no market-brain row; step 4 one row per call with actor `mcp-remote:<owner>` and the words. Not proven on fakes: how claude.ai shows the hits, and real outcome text through the masker.

Run 2026-12-04, 10:57 UTC, read by the validation thread from a claude.ai project through the connectors `Nightshift` and `Nightshift market-brain` (the stable tag was not read from there): steps 1 to 3 passed with other words. `search` for "protected paths" on the market-brain connector listed four `task_outcome` hits (`task:1038`, `task:1036`, `task:1055`, `task:1061`), each with a quote and `unverified: false`; `memory` returned the tenant's page (18 facts, each with source and expiry); the same search on the factory's connector listed no market-brain row. Not run: step 4 (the `door_searched` and `door_memory_read` events), and task 1037 by its title.

Where: outside
Status: passed 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), steps 1 to 3 as the run above says (other words than task 1037's title), step 4 by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: `door_searched` rows 3457 and 3458 for "protected paths" and `door_memory_read` row 3459, each with the actor `mcp-remote:<owner's chat id>`. Not run: task 1037 by its title.
