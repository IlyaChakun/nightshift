# N23. A spec carries all its documents

State: open; built, live check pending

Source: market-brain task #1038, 2026-12-02 (`/mnt/project-files/reports/market-brain-e2e-2026-12-02.md`, 17:57): a spec needed six ADRs, `documents` allowed four per reply, so Lead regrouped them into 0001–0004 and renumbered.

What: `documents` in `schemas/lead-reply.json` holds up to eight files, a PRD and seven ADRs; each stays at 12,000 characters.

Check: T1 `TestALeadReplyHoldsAPRDAndSevenADRs` (`schemas/standalone_test.go`). Live check: the next market-brain spec with more than four documents reaches the card without regrouping.
