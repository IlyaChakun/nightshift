# Lead near misses reach the owner without retyping

Plan: `docs/plan/mvp-followups/README.md`, item N17; source: the live market-brain run of 2026-12-02 in which seven of eleven Lead jobs were bounced by a gate and one ended as "write again". Runs on the owner's Mac stable instance, on a tag that holds N17, in the sandbox channel.

1. Post a planning task that needs two clarifying rounds and a spec, in Russian, with bullet lists in the answers (for example "Сделай план из трёх фаз после PR #15, без сроков, с вопросами ко мне").
2. Answer Lead's questions until the spec card arrives.
3. Read the task with `nightshift status --task <id>`.

Expect: no coverage send-back for "15" or "1030" when the owner names "PR #15" or "задача #1030", nor for "AC-4", "вариант 1", "фазу 1" or "разделу 1.2"; no `lead.rejected` for `understood` or for a text up to 75 words; at most one `lead.rejected` per owner message for a text over 75 words, and the next reply reaches the thread; no "Не получилось ответить" card; an `understood` over 25 words shows cut with "…". A spec card shows each `source_quote` as the owner wrote it. Not proven on fakes: whether a real Builder or Verifier result ever needs the schema repair (the worker log shows none either way), how often a real Lead lands between 60 and 75 words, and the Slack rendering of a cut line.

Where: outside
Status: pending
