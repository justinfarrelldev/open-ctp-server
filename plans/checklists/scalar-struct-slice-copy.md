# Callback-free scalar struct slice copy

- [x] RED: strict callback-free scalar-row copy work predicate, with existing original-copy equivalence/read-order controls retained.
- [x] GREEN: exact simple exported unique JSON field structs only; ordinary scalar fields, actual codecs/ignored/embedded/reference/transform/string-tag rows excluded. Nonfinite/invalid UTF8 retains original fallback. No borrowed callbacks during batch.
- [x] Refactor/review: prior copy.go overlay matched actual28BattleParticipant benchmarks; actual JSON and ownership/f32/f64-bit/error/codec/transform/schema cases, permanent callback ordering,4329initial+54,637post-refactor fuzz executions and normal/race components. Omitted-negative-zero review runtime RED→GREEN; no original flaw count change. Actual RNG-domain benchmark overlaps (no gain claim). UNCHANGED2050history45s race stillFAIL, retained uncredited with CPU profile. See docs/scalar-struct-slice-copy.md.
- [ ] Relevant engine/AI/combat/rules/freeze/vet/build verification, bounded metadata documentation and scoped normal-hook publication without sweeping mixed WIP. Full parity/default/9800/native Driver gates remain open until matching evidence.
