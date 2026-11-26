# Huge seven-AI playable-turn latency

Keep the three successive PG16 human-to-human intervals, ordered gameplay trace, SQL evidence and fresh-game restart as the acceptance boundary. No historical save upgrade work required for this effort.

- [x] Index row boundaries and unambiguous IDs while encoding warm tile sections. Captured opening-round patch replay: 1.52–1.57 s before, 10.4–12.7 ms after (diff only, not encoding or full rounds). All eight patches exactly match. Rev97 typed snapshot and cold diff pass; changed order, duplicates, nil/empty and invalid UTF-8 fall back. Cold PostgreSQL data still uses the normal parser. Measure ordinary rounds and CPU separately.
- [ ] Share one scheduler admission across uninterrupted read-only operations. Third round: 49.96 inclusive CPU seconds; measure eliminated full sweeps. Keep independent execution and post-callback admission.
  - [x] Projection, current callback and ordered match options now share a complete admission on uninterrupted background reads; borrowed contexts re-read the live frontier. Captured paired MatchResources: **3→1 full sweeps per read**, ~15,500→9,475 allocations. The complete service input matches the borrowed path; corrupt final slot and last-poll mutation still rejected. Evidence: `typed-tile-rows/count.log`.
- [ ] Advance private events without cloning the whole scheduler. Check codec renewal, independent branches, aborts and FIFO.
- [ ] Share sealed compiled rules; no mutable graph may escape. Check pin and effective rule errors on ingress.
- [ ] Group consecutive internal callbacks into a private trial; keep cancellation, publication and command boundaries.
- [ ] Reuse replay inputs inside mandatory sweeps without substituting live knowledge for historical observations.
- [ ] Verify installed suite, race, ordered trace, physical writes and <500 ms on each ordinary handoff. Compare original binary separately.
