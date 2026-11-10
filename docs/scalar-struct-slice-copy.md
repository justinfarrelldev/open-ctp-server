# Callback-free scalar struct slices

`jsoncopy` may copy a slice's inline row storage at once ONLY when every row is
an ordinary exported, nonembedded, uniquely named JSON struct with codec-free
boolean/integral/string/float leaves. The existing immutable struct plan establishes
this shape. References, ignored/unknown tags, `,string`, promoted/private fields,
actual row/field codecs and exact row transforms retain recursive copying. A
general transform also disables this preparation. `FieldsOnly` is NOT evidence
of callback absence. No gameplay data or new metadata cache is retained.

The whole cohort is validated before copying: invalid UTF8 and nonfinite floats
retain the original path; omitted negative zero also retains that path because
JSON omission produces positive zero. The scan/copy invokes **no borrowed code**.
Thus it cannot cross an earlier row codec/transform that mutates a later row.
Unlike the previously rejected general struct-slice experiment, a reference- or
callback-bearing row can never enter this path. Its current transform mutation
and permanent earlier-codec mutation regressions still pass. Future field or
codec additions automatically disable eligibility.

## Published-test dependency correction

A later HEAD-only full vet found the published actual-model test referenced
`engine.BattleParticipant`, whose combat declaration is still unpublished. Earlier
working-tree tests/builds do not prove that published test dependency closure.
The published generic test now covers actual `engine.Deadline` rows (28) and the
unchanged seven `RNGDomainState` rows. The actual 28-participant ownership test and
benchmark are preserved in the working combat companion
`scalar_struct_slice_combat_models_test.go` for coherent combat publication, not
removed, skipped or replaced with a fictional combat type. This is a Go test
publication defect, not an original CTP2 bug. Historical participant benchmarks
below describe the working combat cohort, not standalone published combat support.

## Evidence

- Runtime RED for the new work predicate; GREEN; review found omitted-negative-zero
  mismatch, separate runtime RED→GREEN. This replacement-code defect is NOT an
  original CTP2 flaw. No gameplay mechanic or original flaw count changed.
- Independent actual JSON roundtrip reference: nil/empty/Unicode/invalid UTF8,
  full unsigned integers, float32/64 bits/signed zero/nonfinite errors;4329initial
  and54,637post-refactor fuzz executions. Actual row/field codecs, guard-only decoders, exact/general
  transforms and mutable later-row callback ordering are retained.
- Actual engine `BattleParticipant` and `RNGDomainState` output ownership/reference
  checks, plus inventory of candidate types from current State/Event graphs.
- Matched128-row component benchmark8.14–8.32µs→2.91–2.99µs, same2alloc/5400B;
  race171–210µs→78.6–125µs. Actual28BattleParticipants against the exact prior
  `copy.go` compiled through an evidence-only Go overlay:6.30–7.20µs→1.62–2.08µs,
  same7alloc/1552B. Actual7RNGDomains1.85–2.53µs versus2.01–2.09µs overlaps:
  **no RNG-domain speedup claimed**. Overlay does not alter working source/index.
- Whole current jsoncopy package repeated3race;548exact AI normal tops with both
  actual SQL DSNs/no skips; combat127/247named,delivery19/73,receipt19/26 races.
  Combat uses two exact unchanged top-level inventory shards after an aggregate
 55s wrapper timeout (uncredited). No assertions/history/deadlines relaxed.
- Working freeze712, engine/AI/jsoncopy vet and whole build pass. Initial vet
  correctly rejected a static intentionally duplicated tag fixture; identical
  rejection is now tested with dynamic StructOf, not by disabling vet.

**Unchanged2050negotiation/>4096event race STILL45s FAIL**, retained with CPU
profile. No full-turn/full-request/9800/default/native AI Driver/whole-goal claim.
No actor/world/source/original-work-CAS/locked-factory/admission/cancellation/replay/
post-verifier validation is cached, skipped or inferred. Client and source remain
read-only. Evidence: `.git/verification/scalar-struct-slice/`.
