# Owned boolean/integral fixed arrays

`jsoncopy` directly copies an inline boolean/integral fixed array only when neither its array nor its elements require a real codec and no general transform is registered. Typed transforms cannot be registered for scalar/collection types. Other kinds, codecs, transforms and the existing depth fallback keep the recursive path. There are no mutable children, callback reordering, RNG advancement or changes to admission/validation.

The frozen pre-change recursive oracle and standard JSON agree across all supported integral kinds, exact uint64 bounds, zero-sized arrays and 457,997 differential fuzz executions. General scalar transforms still execute once per element; named scalar codecs still reject. The complete copier race suite passed three repetitions.

Matched 56-word benchmarks: normal recursive 1.659–1.755 microseconds versus direct 0.1235–0.1296 microseconds; race recursive 19.97–25.34 microseconds versus direct 0.719–0.721 microseconds. Both retain one allocation/224 bytes. This is **component-only** evidence, not a whole-request speedup. The full AI normal suite passed (548 top-level tests, 27.4 seconds), and the other 547 exact AI race tests passed. The unchanged 2,050-negotiation race history still exceeds its 45-second limit. HTTP/SQL receipts, combat, archive, replay, cancellation and privacy regressions also passed with the current working implementation; none establishes native Driver/default/full-game parity.

## Rejected struct-slice experiment

Do not bulk-copy future struct rows before their ordered field work. A codec in an earlier row can synchronously mutate a later borrowed row; early bulk capture changes the result. A frozen-oracle regression demonstrated `before` versus `after`. The complete struct-slice optimization and field-helper extraction were removed, not repaired with a cache, callback whitelist or weakened assertion. `callback_order_test.go` permanently guards the later-row read order and detached callback result. Evidence is retained under `.git/verification/history129/rejected-struct-slice/` and `borrowed-codec-runtime-red.log`.

No original CTP2 defect is claimed; these are Go representation work and a rejected optimization bug. Broader performance, native/default activation and AI-parity gates remain open.
