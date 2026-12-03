# Search and memory reach a claude.ai project, one tenant only

Plan: `docs/plan/knowledge/README.md`, item K4; design section 13 and the remote door in `docs/design/01-experience.md`. Runs on the owner's Mac stable instance, on a tag that holds K3 and K4, with the remote door of two tenants open.

1. In the owner's claude.ai project with the market-brain connector, ask: "search Nightshift for <words of task 1037's pull request title>".
2. Ask the same connector for `memory`.
3. In the project with the factory's own connector, ask the same search.
4. Count the calls: `scripts/stable.sh compose exec postgres psql -U postgres -d book -c "SELECT tenant, kind, actor, payload->>'words' FROM book.events WHERE kind IN ('door_searched', 'door_memory_read') ORDER BY id DESC LIMIT 5"`.

Expect: step 1 lists `task_outcome` of `task:1037` with a quote and `unverified: false`; step 2 the market-brain memory page as `/ns memory` shows it; step 3 no market-brain row; step 4 one row per call with actor `mcp-remote:<owner>` and the words. Not proven on fakes: how claude.ai shows the hits, and real outcome text through the masker.

Where: outside
Status: pending
