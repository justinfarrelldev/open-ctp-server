# Exact tile reuse at publication

- [x] Red: require unchanged indexed rows to bypass the codec; compare sparse changes to cold bytes and patch.
- [x] Green/refactor: compare owned normalized tile values only at final publication; fall back on cold or unknown inputs.
- [x] Review ownership, invalidation, tests and paired PG97 cold/warm transactions including SQL.

No native handler or command kind grants a write set. The candidate's normalized tile field is already owned, and the old bytes and old normalized tiles come from the **same** typed publication. Only `Frontier()` from that publication supplies an indexed predecessor. `sameGuardTile` checks ID, scalar fields, nullable environment/cost/categories/ruin and ordered inventory (including null vs empty). `cloneTileBatch` detaches each writable leaf at preparation; `ReadOwned` detaches it again. Reordering is safe: comparisons are positional and include identity. Missing typed admission, SQL reader bytes, ambiguous IDs and size changes use the old writer. No bytes from speculative frontiers are published or used as evidence. The assembled world copies even the reused bytes, so subsequent publications cannot retain a chain of old worlds. SQL/patch, validation and transaction boundaries did not change. This is not a general writer journal.

## Real PostgreSQL 16: established Huge/seven, rev97 → 101 → 105

Use two consecutive actor transactions in one service on independently restored rev97 SQL dumps. The first *must* be cold; measuring only that transaction would not exercise a committed tile predecessor. Baseline enables all existing optimizations and disables only the exact-row reuse. Both actors issued two social policies, move, pass. Final canonical SHA-256s `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7` and `7d1d21dfe1f34d68b33a83940701f3555a23a3d560bd5520158d6842bf737179`. All ordered receipt, event, outbox and exploration row hashes matched. SQL patch payloads were 2,175,436 and 2,173,333 bytes in both runs. No SQL write or intermediate snapshot preparation was eliminated.

Gross warm publication: 9,800 row encodes → 9,800 exact typed comparisons + **zero** row encodes. Cold: 9,800 encodes, no comparisons in both. Unchanged costs include all tile clones, validation, index rebuilding, byte copies into a complete canonical document, the section/row diff and one SQL patch statement per final flush. Sparse differential: one middle-row mutation among three encodes only that row, reproducing full canonical and patch bytes.

One instrumented warm actor sample (baseline → reuse). MB is process TotalAlloc, not retained heap. Stage times are nested where noted; do not add `storageWorld`, patch or SQL to `Flush`.

| Stage | ms | allocated MB |
| --- | ---: | ---: |
| All four snapshot preparations | 654 → 606 | 195.16 → 203.07 |
| Final storage world, including all tile comparisons | 19 → 32 | 48.48 → 41.45 |
| PatchJSON | 28 → 497 | 11.59 → 11.81 |
| Apply patch (SQL) | 58 → 341 | 2.18 → 2.18 |
| Complete Flush | 186 → 1,010 | 65.09 → 58.29 |
| Complete warm actor transaction incl. history and commit | 9,817 → 15,917 | — |

Reduced gross encoder work and world allocations, **not** an established end-to-end latency win. With concurrent memory pressure the unrelated cold actor itself varied 17.88 → 113.85 s (identical work); gross warm preparations + Flush allocated 260.25 → 261.36 MB in this sample. Captures, scripts, overlays and ordered SQL evidence in primary repo `.git/verification/huge-seven/exact-tile-publication/` (`measure.sh before|after`, `summarize.py`, `*.measure.log`, paths to SQL row digests on first log line).

Reverse-order repeat on fresh restores (`*.repeat.log`): warm prepare 715 → 626 ms; world 45 → 44 ms, patch 75 → 68 ms, SQL 87 → 92 ms, Flush 379 → 328 ms. World allocations again fell 48.48 → 41.45 MB; all four prepares + Flush fell 260.28 → 254.47 MB. Whole warm actor **10.83 → 12.73 s**, cold actor 22.50 → 20.70 s. Byte/hash and 9,800-row counts replicated. These samples support less final writer work, not a faster turn.
