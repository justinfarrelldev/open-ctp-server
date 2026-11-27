# Locked Governor finish record savepoint

- [x] Aggregate aaf76ffd round 1–3 CPU stack samples. Among direct ordinary owned callback forks, Governor finish led at 790 ms, WorldBegin 770 ms, physical FIFO 750 ms. Excludes phase tails, root validation and snapshots.
- [x] Red/green/refactor: missing API, one changed city invalidating foreign records, and ambiguous-ID fallback each failed before their fix. Detach selected records even on a fixed point; normalize changed records, lend only exact reads. Full-stack movement falls back before any effects. The callback still enters through its normal world, rules and trace guard. No change to `ctpai.cpp:1703–1756` (MakeRoomForNewUnits, queues, garrisons, population).
- [x] Time full replacement including guard costs on PG97 and full rounds; compare ordered outputs and injected rejection against cold.
- [x] Replay an actual entered revision-99 Governor (`CTP_GOVERNOR_FRONTIER`): cold and scoped full callbacks leave the input wire unchanged, publish equal typed worlds, and only the scoped result retains map storage. Red with the 5dcbf73d Governor overlay; green on this implementation.

## PG97 and round evidence

Evidence: `$GIT_COMMON_DIR/verification/huge-seven/governor-record-writer/`. `trace.py` times both the fields function (including comparisons and fallbacks) and the complete guarded Governor handler. Compare `before/round.log` to `final/round.log` (not the intermediate `after/round.log`). Both are fresh 9,800-cell PG16 runs. No snapshot, phase-tail or validation changes.

| Round | Scoped / locked Governors | Field forks, baseline → scoped | Complete handlers, baseline → scoped | Round, baseline → scoped |
|---|---:|---:|---:|---:|
| 1 | 9/9 | 213 → 243 ms | 463 → 627 ms | 40.08 → 53.88 s |
| 2 | 9/9 | 257 → 319 ms | 666 → 888 ms | 36.67 → 50.80 s |
| 3 | 9/9 | 290 → 293 ms | 754 → 822 ms | 47.18 → 57.73 s |

All three round hashes and receipt counts (44/76/108) matched. Both arms failed the existing 500 ms round latency gate. The replacement removes **27 ordinary whole-world Governor forks** but did not improve measured round timings. Concurrent build and test load varied across arms.

PG97 restore, four-command actor: one Governor at rev99. First pair: fork 26.9 → 45.6 ms; complete 76.7 → 159.1 ms; drive 10.69 → 14.97 s. Reverse-order repeat with the same prebuilt probes and independent restores: fork 53.3 → 26.6 ms; complete 121.4 → 84.1 ms; drive 12.23 → 12.09 s. **No consistent latency win.**

`compare.py`: rev101 `41d0d85a…` on accepted locked/old/cold, identical ordered receipts/events/outbox/exploration (101/102/102/14). Injected rev99 suffix rejection after the scoped Governor preserved only the recoverable first receipt at rev98 `bcca6082…`, identical to cold (98/99/99/13). The cold-accept harness has a separate callback-count assertion (expected 57): it observed the identical 55 dispatcher steps on both baseline and replacement, after producing the matching rows. Both rejecting harnesses passed all checks.
