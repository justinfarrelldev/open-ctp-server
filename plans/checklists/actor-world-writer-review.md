# Actor world writer independent review

## Correctness fix (separate commit)
- [x] RED: reproduce cold Army slice capacity for lengths 0–17; audit Cities/Nations/Units/Overlays through cold and warm savepoints.
- [x] GREEN: non-lendable Army graphs use the whole-slice codec, preserving decoder allocation/capacity and marshal-before-decode semantics.
- [x] RED: moved arrays change NaN versus nested-decoder error precedence (including errors in later rest fields).
- [x] GREEN: split-copy failures repeat the original field copier for exact error ordering/type/context.
- [x] Drive actual CreateBuilding → entered ZeroProduction from the captured Governor fixture; exhaust generation at the interface ordinal after stock/receipt mutations. Compare cold/warm errors, frozen wire state, stock, receipts, FIFO and parent graph identity.
- [x] Race tests and normal-hook atomic correctness commit. Evidence: common git directory `verification/huge-seven/actor-record-review-fix/race.log` (including actual ZeroProduction late refusal).

## Architectural tile cut
- [ ] Classify every residual whole-tile copy by common caller/reason on the actual three-round route and PG97.
- [ ] RED/GREEN: transaction-owned immutable tile base and sparse copy-on-write at nested savepoints, with unknown/escaping ownership materialized.
- [ ] Route the largest common producer families, retaining public State API and cold boundaries.
- [ ] PG97 accept/reject and three-round copy-count/trace/SQL differential proof.
- [ ] Independent review and separate architectural commit.
