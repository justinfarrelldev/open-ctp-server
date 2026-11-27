# Actor world writer independent review

## Correctness fix (separate commit)
- [x] RED: reproduce cold Army slice capacity for lengths 0–17; audit Cities/Nations/Units/Overlays through cold and warm savepoints.
- [x] GREEN: non-lendable Army graphs use the whole-slice codec, preserving decoder allocation/capacity and marshal-before-decode semantics.
- [x] RED: moved arrays change NaN versus nested-decoder error precedence (including errors in later rest fields).
- [x] GREEN: split-copy failures repeat the original field copier for exact error ordering/type/context.
- [x] Drive actual CreateBuilding → entered ZeroProduction from the captured Governor fixture; exhaust generation at the interface ordinal after stock/receipt mutations. Compare cold/warm errors, frozen wire state, stock, receipts, FIFO and parent graph identity.
- [x] Race tests and normal-hook atomic correctness commit. Evidence: common git directory `verification/huge-seven/actor-record-review-fix/race.log` (including actual ZeroProduction late refusal).

## Architectural tile cut
- [x] Classify every residual whole-tile copy by common caller/reason on the actual three-round route and PG97 (`actor-tile-journal/classification.txt`, before/after whole-callers files).
- [x] RED/GREEN: transaction-owned immutable tile base and sparse deep-record copy-on-write at nested savepoints, with unknown/escaping ownership materialized. Public contiguous root writes remain O(N), not paged COW.
- [x] Route common actor record callbacks, private FIFO vision/city/phase tails, non-orbital ArmyBegin, strategic/influence trials and physical ResetMovement/KillTile through the common tile writer. BuildFront/wonder, orbital, constructor, movement and map-wide bodies retain full materialization.
- [x] PG97 accept/reject and three-round copy-count/trace/SQL differential proof (full artifacts under common git `verification/huge-seven/actor-tile-journal`).
- [x] Self-review: actual KillTile kernel, cold/borrowed/unknown lease revocation, writer separation, aliases, spare capacity, malformed selectors and mixed packed/generic batch codecs. Mixed UTF8 batch capacity regression reproduced RED across lengths0–128, then GREEN; such batches materialize and cannot acquire lexical proof.
- [x] Separate architecture implementation commit through normal hook. Independent review remains required.

## Tile architecture evidence and remaining work

Baseline: corrected record writer `c64b77b3`. Every one of the670 whole 9,800-tile forks is classified by its actual common caller stack. Major classes: ReadOwned106; executionClone108; owned callback101; actor record callbacks/trials95; ordinary clone trials79; private FIFO67; handoff/endUnits54; economy33; planning16; other11. Cold public/unknown boundaries are not silently converted into trusted read scopes.

| Workload | Whole deep tile forks | Deep tile records | Codec-input bytes |
| --- | --- | --- | --- |
| Three rounds | 670 → 484 | 6566000 → 4743956 | 4597992691 → 3320430257 |
| Full PG97 accepted actor | 21 → 16 | 205800 → 156808 | 144397449 → 110022992 |
| Full PG97 late-refused actor | 19 → 14 | 186200 → 137208 | 130645311 → 96270854 |

Additional contiguous shallow roots:27 (38102400 bytes) across rounds; one (1411200 bytes) per PG97 arm. Sparse deep tile copies:756 across rounds and8 per PG97 arm.351 lexical read forks avoid rescanning;227 forks still perform full tile checks. Codec-input bytes are not physical heap bytes; shallow-root bytes use actual Tile size. Initial immutable-base copies are included, not hidden.

104 ordered commands,1598 callback entries and107 state/result hashes remain identical; trace SHA256 `f676fe53370ec3658ac00d413a0f8cfdab6b32e3f4e0bfec33bbf6817954b1aa`. All four SQL tables match. PG97 original accept/refusal assertions and expected revision101/revision98 hashes match. `compare.py` and `tile-counts.py` reproduce the checks.

Installed engine/service tests pass (118.317s /5.065s). Captured/targeted race tests pass including real CreateBuilding→ZeroProduction late rollback and actual KillTile COW mutation; vet and diff checks pass. No scheduling admission, service observation, persistence or public State shape changes.

No end-to-end speedup is established. Instrumented profiles are retained under `profiles/`; candidate total CPU was higher under concurrent validation load, with tile-journal checks roughly0.6–0.8s/round in the first candidate. Copy reduction is not a performance-completion claim. Residual484 whole tile forks include214 ReadOwned/command-clone boundaries,54 handoff/endUnits clones, actual world-wide ecology and physical constructor/movement work. The global result, shallow-root cost and remaining checks should drive any further internal paged/read-write API decision.
