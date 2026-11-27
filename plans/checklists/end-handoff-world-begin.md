# End handoff: global Pollution::BeginTurn

- [x] RED: before implementation the enabled WorldBegin allocation differential failed (4,283 warm vs 4,284 cold allocations).
- [x] GREEN: reuse the completed field-codec copy only on a private `context.Background()` callback with absent observation trace and exact codec input/output equality. Preserve the validation-before-normalization boundary, guarded publication and cold fallback.
- [x] Refactor: name the ecology trial preparation seam for both canonical and already-owned trials. Verify `Pollution.cpp:327` (`Pollution::BeginTurn`); no pollution mechanics or event order changed.
- [x] Exercise actual planner-to-peer `runNativeSourceEndHandoff` with pollution enabled. Running only `TestEndHandoffRunsWorldBegin` under `-coverprofile` reaches `normalizeOwnedWorldBegin`'s successful return. A repeated peer Begin fails late with unchanged handoff bytes.
- [x] `TestWorldBeginOwnedEcologyWriter` checks sorting, isolated outputs, preflight denial, validation fault precedence and custom-context equivalence. Three focused runs measured 2,488–2,489 vs 4,285–4,287 allocations per enabled callback (~42% fewer); not a turn latency measurement.
- [x] Focused tests, focused race, full engine test binary from primary checkout and `git diff --check` passed. Planning, scheduler and publication unchanged.
