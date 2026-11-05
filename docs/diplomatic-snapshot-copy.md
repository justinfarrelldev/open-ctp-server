# Owned diplomatic snapshots

## Boundary

The actual full negotiation-history race profile attributed 1.83 sampled CPU
seconds to `PersistentDiplomacy.Snapshot`: every snapshot serialized and reparsed
its complete typed state. Snapshot now uses the same JSON-semantic ownership
copier as execution, extracted to `internal/gameplay/jsoncopy` rather than
maintaining a second growing peer/strategy/policy field list.

This copies representation, **not** domain validity, replay approval, actor/work
CAS, source chronology, native birth, rule identity, current-world facts, factory
permission or command authority. No gameplay value/result is memoized. Immutable
reflection field plans contain only fixed model type/field metadata. Native
nullable knownness, complete peer fields (including working native pact facts),
source policies/strategy composition, counts above 2^53 and private state remain
owned and unchanged. There is no new observer/public serialization or activation.

## Semantics and maintainability

Ordinary struct fields copy directly into owned destinations; pointer/slice
storage is newly allocated. JSON omission, invalid UTF-8 replacement and nil/empty
shapes match the former whole round trip. Maps/interfaces, RawMessage, timestamps
and custom codecs retain real encoding/json semantics. Addressable pointer/slice
fields preserve pointer-only encoders; unaddressable root values remain distinct.
Embedded/private/ambiguous/unusual-tag or future unknown tag-option structures
fall back to their actual codec. Reflection recursion is bounded at 64 levels,
after which the normal codec preserves deep/cyclic rejection behavior.

Snapshot historically returns no error. Unsupported/nonfinite or custom-decoder
errors therefore retry its exact frozen original whole-codec fallback, preserving
its existing zero/partial result rather than inventing successful state. This is
not admission: current domain/input validation remains mandatory. Current model
codecs are internal stateless representation codecs, not arbitrary callbacks.

The engine retains its explicit RulesPin compaction/UTF-8 transform and audited
Tile/queued-command/control guard-only decoder exceptions. New custom encoders
automatically disable field-only exceptions. Nested codecs, all existing state
admissions/normalization, preflight denial propagation, full queued trials and
Apply's second post-verifier validation remain. No speculative COW is introduced.

## Red / green / refactor and review

* Runtime snapshot allocation RED: original and actual both 200 allocations.
  Owned copying passed at 87 initially; the final richer source/overlay fixture
  uses 94 allocations in non-race benchmarks (original 206).
* Frozen whole-original snapshot oracle compares the complete output, actual
  source-constructor/attribute boundary, large integers, UTF-8, nil/empty, nonfinite
  fallback and independently owned participant/peer/negotiation/promise/source/
  strategy references. The synthetic representation fixture is not native birth
  or original-work-CAS acceptance.
* Shared copier codec/ownership/concurrency/deep-cycle tests caught pointer-only
  encoder and invalid/ambiguous tag mismatches before publication; both runtime
  regressions are corrected. These are Go representation implementation issues,
  **not original CTP2 defects** and do not change the original flaw register.
* Complete engine JSON-oracle/schema/ownership tests remain; second-admission
  hostile callback, ordinary/native consumer and actual TEMP SQL tests protect
  the execution integration. Source mechanics/RNG/constants are unchanged; no
  CTP2 behavior or source flaw is introduced/preserved by this optimization.

## Measured acceptance and remaining limits

At the original 45-second test / 55-second outer deadlines, exact inventories:

* Engine 1153 top-level / 2083 named normal tests pass, no skips. Complete race
  inventory is also covered: two heavy parents require their unchanged exhaustive
  2-controller threat histories and 2x8 inspection subcase shards. Each keeps all
  128 accepted threats/restart/rejection checks or the full 9800-cell authority;
  no test assertions/history/coverage were shortened. Earlier aggregate timeout
  invocations are failures, not passes.
* AI 525 top-level / 964 named normal tests; 524 / 963 named race tests pass,
  including the unchanged governor full history (22.85s). The complete 2050-round
  diplomacy race **still times out at 45 seconds**. There is no full-AI race pass.
* 899 named visibility/HTTP/events/store race cases and 112 top-level / 207 named
  service races use the actual disposable TEMP PostgreSQL DSNs, with no skips.
* Integrated working source/owned/health validation races (32 top-level / 47
  named), actual V3 pact representation ownership, hostile borrowed-pin callback
  and all eight HTTP/cell TEMP SQL mode/cohort cases pass. Initial working engine
  run skipped three installation cases; the final actual-installation rerun has
  no skips. Working freeze672, isolated freeze556, vet/build and unchanged normal
  hook pass; source/index preservation is separately guarded at publication.
* Shared copier tests pass three repeated focused race runs. Whole-snapshot
  differential fuzz ran only **3 executions / 6 seconds**: very limited coverage,
  not broad fuzz acceptance.
* Three 20-iteration snapshot kernel samples: original 213-309us, 45.8-49.1KB,
  206 allocations; owned 48-71us, 19.25KB, 94 allocations. These are snapshot
  kernels under concurrent test load, **not** whole-turn/request timing claims.

Evidence: `/tmp/ctp-ai-parity-recovery/snapshot-copy-*`, including exact inventories,
`test-audit.json`, runtime RED/green, codec edge RED/green, actual SQL logs and
unchanged full-history failures. Full native/source provider preparation, changed
fog/planning keys, callback-safe queued ownership and sparse/dense all-four-mode
9800 whole-turn acceptance remain required by the parent performance plan. Combat
and the unchanged complete AI-parity goal remain open. No client/deployment work.
