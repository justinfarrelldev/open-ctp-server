# Rules cloning: nil-reference preservation

Part of the full AI performance goal; no subagents. Does not complete whole
requests/turns, native defaults/Driver or the six reported issues.

- [x] RED: known closed rules structs with only nil mutable references must retain exact values without an unnecessary reflected temporary allocation.
- [x] GREEN: skip repair of nil references already copied in owned struct rows; allocate standalone structs only when a nonnil mutable reference needs repair.
- [x] Refactor/self-review; frozen original oracle, nil/empty/nonempty/pointer/nested structs and detachment/concurrency; component benchmarks and fuzz.
- [ ] Unchanged 2,050-negotiation race/history/admission/deadline evidence, full rules/consumer regressions, freeze/vet/build and coherent atomic publication preserving unrelated index/work.
- [ ] Stable unchanged2,050-negotiation race plus whole sparse/dense9,800 requests/turns/all modes/native/default/Driver/full-game performance acceptance and full AI/six-issue completion (not substituted by this copy kernel).
