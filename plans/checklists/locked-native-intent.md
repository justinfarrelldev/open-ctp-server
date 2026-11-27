# Locked actor decision input and intent

- [x] Review the 140 cold sweeps left by the held scheduler producer. Of those, 28 were under `requestNativeParticipantBody` (11 also whole-state controller projections) and 4 at immediate country advancement. Keep SQL snapshot ingress, command admission, locked SQL evidence, changed-fog handling and publication outside this scope.
- [x] Built-in locked batch opens the actual callback in engine code and supplies a detached decision input, not `State`, `Inspector`, request origin, forecast closure or admission. The chooser returns data only. The engine binds it to the current callback, actor, pins and original old work. The planned body and work are matched against a fresh EXECUTE request after the exact-prefix transfer, and an owned offer/decision cannot be reused (including by copying its handle). Normal command/body checks and both live old-work/CAS checks remain. Existing public and unrestricted factory paths retain their original diagnostics.
- [x] Convert Government, Research, fiscal known-none, Readiness, Slider reset, plain Matching and PlayerEnd. Use the existing policy implementations on detached own values; continue to bound observed Government census without projecting foreign city identities. Research may read public player ordinals and the actor's own agreements. Keep original fallible observer checks for supported inputs and return unsupported facts to the original factory at the same callback; no dispatch restart. Map needs the full observer producer, slider-search needs a numeric forecast interface not backed by `State` in the chooser; both stay cold. Changed fiscal rates and higher-priority matching opportunity types also stay cold.
- [x] Invalidate this intent route before every State-taking fallback, including the built-in adapter, and do not restore it when that escaped trial is transferred into execution. The fallback constructor is lazy: it does not receive the original root on a fully supported plan. Changed fog, borrowed context and configured factory/verifier cannot import the proof. The detached synchronous path shares only actual callback admission; selected tuple and command/work checks remain live, including MatchResources task and ordering.
- [x] TDD controls: missing decision API red; detached old-work payload, exact offer mismatch/single use and copied decision rejection. A declined slider and rejected fallback run once at the original callback. Captured PG97 Government declined to legacy known-none, then the entire legacy callback/RNG/FIFO trace and planned command matched cold; the detached path did not reopen. Test configured verifier and changed-fog rejection, and explicitly reject a foreign body kind. Independently committed held-run regressions (`3b14038d`): StopPlayer=nil preserves consumed BeginScheduler with ProcessMatches queued; unrestricted factory corrupting a foreign slot after building its result receives the original cold error.
- [x] Original-source review: `ctpai.cpp` `CtpAi::BeginTurn` and `CtpAi_ProcessMatchesEvent`; `PlayerEvent.cpp` end callbacks; `scheduler.cpp` `Match_Resources`. This lane does not change chooser math, ordering, world writes, actor record savepoint ownership, SQL, or storage.

## Complete real PostgreSQL replay

Evidence: `$GIT_COMMON_DIR/verification/huge-seven/historical-slot-1795752184/closed-dispatch-pair/locked-native-intent/` (`baseline/` on `3b14038d`, `final-reviewed/`, `policy-inventory/`, `run.sh`, `count.py`, `closed_counts.py`, `intent_counts.py`). All counters are verification overlays inside `SCAN_START`…`SCAN_END` of the real Drive.

| Metric | Baseline | Detached intent |
|---|---:|---:|
| Cold scheduler sweeps | 140 | 117 |
| Cold slot calls | 4,480 | 3,744 |
| Selected slot calls (855 dispatch + 52 exact writer) | 907 | 907 |
| **Total slot calls** | **5,387** | **4,651** |
| Archived Matching pass iterations | 1,760 | 1,588 |
| Sort provenance comparisons | 235 | 212 |
| Full Sort edge replays | 3 | 3 |

Of the 23 removed sweeps, 15 were below the policy request (28→13, including 11→5 controller projection sweeps and 15→7 post-factory sweeps; groups overlap the whole-state total), 4 were immediate country advancement, 2 repeated accepted-body scope checks, and 2 repeated the positive matching offer's reference check. Actual detached choices: four planning known-none callbacks (Government, PublicWorks, Science, Research), plus planning Move and PASS; Move and PASS each consumed an exact EXECUTE offer. Seven actual legacy factory calls remained: one Map, one Readiness, two Slider resets, and three Slider searches. The first command's Map State escape also invalidates readiness and reset on that trial, including its submit continuation. No readiness or slider coverage credited to this PG run.

Both PG16 runs restored the PG97 capture and submitted `set-social-policy`, `set-social-policy`, `move-unit`, `pass`. Both reached revision 101 with SHA-256 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. Sorted SQL receipts (101), events (102), outbox (102), and exploration (14) compare byte-for-byte. Instrumented Drive: 11.574 s vs 10.471 s under a shared host; no causal latency/whole-round claim.

- [x] Focused differential tests and vet. The initial installed run caught the engine's direct legacy journal fixture constructing a decision without an intent-use token; that legacy construction is now accepted as before and its test passes. No integrated freeze-manifest refresh or whole-round latency gate in this lane.
