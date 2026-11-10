# Rules cloning: nil-reference preservation

Part of the full AI performance goal; no subagents. Does not complete whole
requests/turns, native defaults/Driver or the six reported issues.

- [x] RED: known closed rules structs with only nil mutable references must retain exact values without an unnecessary reflected temporary allocation.
- [x] GREEN: skip repair of nil references already copied in owned struct rows; allocate standalone structs only when a nonnil mutable reference needs repair.
- [x] Refactor/self-review; frozen original oracle, nil/empty/nonempty/pointer/nested structs and detachment/concurrency; component benchmarks and fuzz.
- [x] Unchanged 2,050-negotiation race/history/admission/deadline evidence (one44.80s pass then repeat45s timeout, unstable/open), full334rules/111native/556AI normal/127combat/19delivery/19receipt regressions, four genuine configured readiness SQL modes, freeze/vet/build and normal-hook atomic6052e95b publication preserving3166 unrelated staged entries/3774working hashes. Post-publication ownership races/freeze pass; stable history/full native/default gates remain below.
- [ ] Stable unchanged2,050-negotiation race plus whole sparse/dense9,800 requests/turns/all modes/native/default/Driver/full-game performance acceptance and full AI/six-issue completion (not substituted by this copy kernel).
