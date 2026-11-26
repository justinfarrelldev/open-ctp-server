- [x] Trace the locked read, post-visibility capture, history append and flush boundaries.
- [x] Red: compare captured reads and persistence to independent canonical paths; mutate inputs and readers.
- [x] Green: admit once before staging, return owned reads without full validation.
- [x] Refactor/review ownership, zero state, sequence/scope checks, cancellation and cold fallback; run capture and package tests.

Measurement: `BenchmarkCapturedBatchFrontierRead`, `CTP_VALIDATION_CAPTURE` set to a real 9,800-tile turn-2 state (revision 67, sequence 68), `-benchtime=3x`. Validating clone: 621,933 allocations/read; snapshot: 303,339. This is a reader-only comparison, not turn latency. The service allocation test also fails when a validation pass is reintroduced via an overlay.

Verified independently against both previous typed reads and canonical storage bytes, including noncanonical text and post-command fog. The isolated sparse-movement PostgreSQL test passed the real evidence writes, stale-CAS rollback, restart and replay. No store, scheduler, dispatcher, visibility or mechanics changes; no freeze or commit.
