# Matching wire across actor-batch frontiers

- [x] Red: the unchanged-row reuse test failed before the sequence existed. Green: consecutive matching rows reuse the same encoded fragment. Changing nested mutable fields, null vs empty checkpoint, predecessor or current checkpoint misses even when the digest is held constant.
- [x] Keep the journal on the synchronous AI transaction, not the service, a reader, or a published world. One previous generation only. Full validation and all fallible field codecs still run on intermediate commands. Neither actor, revision nor digest proves wire equality. The exact remainder JSON plus both immutable binary checkpoints do. No whole-world comparison.
- [x] Compare cold/warm error text (late NaN after a reused record, invalid schema, unencodable audit), owned read mutation and byte-for-byte canonical output. Review source boundary: retail `ai/strategy/scheduler/scheduler.cpp` orders goals and matches; no changes to that execution order, goal policy, current FIFO, source validation or authority.
- [x] Run the complete established account-13 actor transaction and late rejection/recovery against independent PG16 restores; compare durable rows, not just accepted command counts. Store CAS/flush and rollback tests pass unchanged.

## Established PG97 result

Base `32f087a9`, 9,800 tiles. Both runs executed set-social-policy, set-social-policy, move-unit, pass. Final rev101 SQL canonical JSON bytes and all 10,145 ordered state-part rows identical. All ordered row hashes equal in receipts (101), events (102), event outbox (102) and exploration history (14). Rev101 SHA-256: `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. Reject the rev99 locked suffix instead: both rollback/re-admit the first command, rev98 `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949`, identical canonical, parts and four SQL tables.

| Snapshot preparation (MB allocated, decimal) | rev98 | rev99 | rev100 | rev101 | sum |
| --- | ---: | ---: | ---: | ---: | ---: |
| Independent cold preparation | 66.13 | 65.98 | 67.03 | 66.90 | 266.05 |
| Actor journal | 70.45 | 50.15 | 51.21 | 54.44 | 226.24 |

Process TotalAlloc differences around preparation only, same fixed-clock PG driver, no forced GC. Less allocation over the full batch (−15%); first frontier costs more. In this single shared-host pair summed preparation time was 449 vs 468 ms, full driver 13.76 vs 15.16 s: **no demonstrated elapsed-time gain**. Only matching records are journaled; HumanSort, slot shells, validation, private clones and the final SQL write still cost work.

Replay source, instrumented overlays, captures, SQL outputs and logs: `.git/verification/huge-seven/matching-wire-journal/{run.sh,cold-run.sh,cold,reuse,reject-cold,reject-reuse}` in the primary repository; fixture `huge-seven/established-ai`. Based on `tools/verification/native-source-prefix.sh` with `prefix` for both arms, only the snapshot writer changed. Run `TestCapturedMatchingWireSequence` with `CTP_VALIDATION_CAPTURE` set to `state97.json` for the independent canonical/ownership comparison.
