- [x] Inspect batch frontier, canonical admission, CAS and evidence writes; inspect supplied CPU profile.
- [x] Red: exercise deferred encoding, canonical error parity and final-only materialization.
- [x] Green: defer complete world encoding to final flush without deferring per-action admission or evidence.
- [x] Refactor, measure, review and run package tests.

Measurement: `BenchmarkBatchWorldEncoding`, 5 actions on a synthetic 9,800-tile world, 5 iterations per sample, 5 samples. Median eager vs final-only: 23.84 vs 17.27 ms; 19.02 vs 13.87 MB per batch. Measures canonical admission/encoding only, not turn latency. The supplied whole-run profile attributed 7.09 s cumulative (0.66%) to `CanonicalStateJSON`.
