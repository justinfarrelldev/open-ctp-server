# Write-driven storage: HumanSort checkpoint field

- [x] Reproduce the missing field writer (`human-sort-wire-red.log`). Reuse only the exact binary value minted by `freezePassCheckpoint`; its immutable `raw` and presence bit are the key, not a digest, revision, row offset, or command kind. A changed key emits a fresh canonical field. All other HumanSort fields still run their normal codecs in wire order. Do not concatenate checkpoint and mutable siblings just to split them apart for SQL: record fragment spans until final publication.
- [x] Keep fragments private to the actor transaction. Publish the next journal only after successful preparation. Keep at most two generations (2 MiB charged binary keys + field buffer capacity per generation; small/fat checkpoints stay cold). No extra encoding in the gameplay checkpoint producer or decoder. No change to `passCheckpoint`, matching-row reuse, store/CAS, receipts, outbox, or restore. This is **one field's** write set, not a whole-game mutation journal. Execution-model item 5 remains open.
- [x] Check byte identity after changed siblings and changed binary with unchanged digest, null/empty, malformed sibling errors, budget exhaustion, current/history row order, and snapshot reader isolation. Review against retail `ai/strategy/scheduler/scheduler.cpp` (`Match_Resources`) and the installed `aidata` catalog: no scheduler, policy or goal ranking changes. Focused captured engine batch tests and complete stateparts/store unit suites pass.

## Fresh PG16 restore: 9,800 tiles, account-13, revision 97

Evidence: `$GIT_COMMON_DIR/verification/huge-seven/human-sort-checkpoint-writer/`. `run.sh` / `peak-run.sh` are test-only Go overlays with the existing fixed-clock `established-ai` probe. Base is `8e0665ba` **with** the existing matching wire journal. `base-accept`, `after-accept`, `final-accept` each executed set-social-policy, set-social-policy, move-unit, pass. Compare `parts`, `canonical` and the four ordered SQL row-hash files with `cmp`.

| Measurement, four accepted commands | Base | After | Final (peak instrumented) |
|---|---:|---:|---:|
| HumanSort fields actually base64 encoded | 8 | 2 | 2 |
| Binary bytes presented for those encodes | 2,046,308 | 511,577 | 511,577 |
| New journal unique payload bytes at peak | 0 | — | 1,199,705 |
| Whole snapshot preparation TotalAlloc, bytes | 208,951,608 | 205,231,120 | 203,934,704 |
| Preparation including writer, ms | 581 | 736 | 466 |
| HumanSort writer alone (included above), ms | 40 | 37 | 44 |
| Driver wall time, seconds | 19.94 | 49.52 | 17.27 |

Peak counts unique backing addresses for binary keys and encoded field buffers across both active generations, not total RSS or map metadata. Some input storage was already live. No eager producer cost has been moved outside the measured snapshot interval. Process-level allocation totals and wall times are noisy under concurrent builds. The reduction in field encodes is repeatable; **no demonstrated end-to-end elapsed improvement**. Full validation, world normalization, local copies, mutable provenance encoding and the final patch remain.

`base-accept` vs both after runs: byte-identical canonical SQL output at rev101, aggregate SHA-256 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. All 10,145 ordered parts, 101 receipts, 102 events, 102 outbox, 14 exploration evidence rows identical. Injected rev99 locked-factory rejection (`base-reject` / `after-reject`) rolls back, then re-admits the first slider at rev98; both canonical hashes `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949`. All 10,143 parts, 98 receipts, 99 events, 99 outbox, 13 exploration rows identical (driver wall times 32.23 s and 290.76 s under contention). No save format or SQL migration.
