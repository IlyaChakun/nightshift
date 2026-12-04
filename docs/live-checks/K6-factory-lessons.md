# A factory lesson is found from two tenants

Plan: `docs/plan/knowledge/README.md`, item K6; design section 28. Runs on the owner's Mac stable instance, on a tag that holds K6, with two tenants (market-brain and the factory's own).

1. After the upgrade, read the start log: `scripts/stable.sh compose logs nightshift | grep "lesson cards indexed"`.
2. In the market-brain channel, send `/ns search lockfile`; in the factory's channel, the same.
3. From the owner's claude.ai project, ask each connector's `search` for "protected paths".

Expect: step 1 names 3 cards; steps 2 and 3 list `[learning] lesson:...` for both tenants, and neither lists the other tenant's task outcome. Not proven on fakes: the image's `/lessons` folder, and how a real request's words find a card.

Run 2026-12-04, 10:57 UTC, read by the validation thread from a claude.ai project through the connectors `Nightshift` and `Nightshift market-brain` (the stable tag was not read from there): step 3 passed. `search` for "protected paths" listed the `learning` hit `lesson:spec-asks-for-protected-paths` on both connectors, and the factory's connector listed no task outcome of the other tenant. Not run: step 1 (the start log) and step 2 (`/ns search` in chat).

Run 2026-12-04 on `factory-stable-2026-12-04.2` (160b376), by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read: step 1 passed, the start log reads `"msg":"lesson cards indexed","cards":3,"added":0,"dropped":0`. Still not run: step 2.

Where: outside
Status: pending
