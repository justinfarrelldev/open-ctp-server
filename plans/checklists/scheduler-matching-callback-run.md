# BeginScheduler through matching dispatch (#4)

- [x] Profile private-branches round 3: 5.04 s BeginScheduler, 6.87 s matching prefix, 15.05 s ownedCallbackTrial (inclusive, not additive). `ctpai.cpp:796,867` inserts ProcessMatches at tail.
- [x] Differential from captured primary: match world, decision, failure receipt and borrowed boundary.
- [x] Join consecutive scheduler and matching work without exposing speculative work to policy or physical bodies.
- [ ] Review remaining yields and quantify ownership boundaries; parent owns combined gate.

- [x] Scheduler release and matching prefix now share one full-world ownership trial instead of two on the uninterrupted FIFO path (primary/PRE/POST, real entry, squad classification, matching cycles up to a dispatch decision). Borrowed contexts publish at the old scheduler boundary. Failed entry retains POST; failed matching retains entered ProcessMatches including unnormalized writer image. Renew turn + diplomatic envelope before classification. The captured positive case retained identical state and decision; generation exhaustion separately checks both failure roots. `BenchmarkSchedulerMatchingPrefix` (one iteration): 112,696→84,963 allocations, 32.95→17.59 MB. Not a round-time measurement.
