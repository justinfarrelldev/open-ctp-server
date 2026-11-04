# Queued-envelope JSON work

Performance only. No mechanics, receipt, projection, source-profile, queue ordering,
RNG, CAS, callback or validation authority changes. Client work remains user-owned.

## Boundaries

`cloneOwnedState` previously reparsed each complete `TurnPolicyCommand` through its
custom decoder, including its already typed envelope and raw payload. That decoder
only guards raw optional `native_physical_binding` ambiguity. A typed envelope
cannot encode duplicate, null or case-aliased envelope keys. Its fields can use the
existing JSON-semantic owned copier instead. All nested codecs still execute,
including native physical bindings and raw payload compaction/escaping. Every
field participates automatically; no shallow copy or shared payload is introduced.
A future JSON/text encoder disables this exception. Decoder changes must revisit
this guard-only assumption. Other custom codecs retain their old path.

Untrusted queued JSON still decodes all fields normally. An additional one-sided
absence proof avoids a token-by-token optional-key scan only for escape-free,
ASCII object bytes containing no case-folded `native_physical_binding` substring.
Unicode, escapes, matching substrings even inside values, null/nonobjects and any
uncertainty use the original decoder. The fast path does not parse JSON or approve
field types: ordinary Unmarshal still checks complete syntax, fields and numbers.
Selected native bindings retain all closed child/envelope guards.

Execution copies remain complete, including nonempty queues. Pre/post callback
validation, speculative trial rollback, cancellation, canonical admission and
cache ownership remain intact. No trusted factory or new durable format is added.
No original CTP2 bug is implicated; these are redundant Go JSON operations.

## Red / green / refactor

* Actual allocation RED:128 typed rows9743 allocations versus1154 field-semantic
  reference; absent optional guard93 versus10 plain-field decode allocations.
* The public custom decoder necessarily delegates through JSON once more than a
  plain struct. Its gate compares equivalent minimal public delegation, rather
  than requiring impossible zero delegation overhead. A first alias implementation
  also allocated once per row; extracting the existing struct-field copier removed
  that cost instead of relaxing the typed-copy budget.
* Tests compare complete legacy payloads/UTF-8/large integers/nil/raw escaping with
  the former JSON round trip, actual native upgrade bindings and a whole selected
  state. Mutating copied payloads, units, requests and invalidations cannot reach
  input. Invalid nested native bindings still reject. Escaped/Unicode/case/null/
  duplicate/malformed and nested-marker admission matches the frozen old decoder.

## Measurements and verification scope

128 complete queued-action envelopes, three20-iteration paired samples, normal Go
build, including each full clone/decode operation:

| Kernel | Original | Prepared |
|---|---:|---:|
| Owned queue copy |0.90–1.05ms /441–444KB /11664–11665allocs|0.17–0.21ms /103KB /1154allocs|
| Public queue decode, absent binding |0.80–0.91ms /410KB /11662allocs|0.34–0.41ms /115KB /1422allocs|

These are kernel measurements, not whole-turn/network/AI acceptance. No retained
world cache or additional retained game data is introduced. Type-only copier plans
remain bounded by fixed engine model types.

Isolated normal engine inventory:1129 top-level/2020 named passes, with actual TEMP
PostgreSQL and installation environments set; no skips. Relevant engine races:
224 top-level/368 named. Consumer races:893 named across visibility/HTTP/events/
memory SQL. The complete isolated service race inventory:112 top-level/207 named,
including actual TEMP PostgreSQL CAS/replay/authority cases; no skips.

The unchanged governor evicted-rejection full-history race first timed out45s on
the parent while submitting the delayed request. Intermediate profiled optimized
execution reached history replay but still timed out45s. Final unprofiled race
binary passed the entire unchanged body in44.72s under the original45s test and55s
outer bounds. This is little timing margin, not a general full-AI race pass or a
reason to increase budgets. The separate long diplomacy history and all-mode9800
whole-turn acceptance remain open. No history, restart or assertion was shortened.

Evidence: `/tmp/ctp-ai-parity-recovery/queued-json-*` and the original
`governor-full-history-*` profile/control artifacts. Publication, integrated-WIP
checks and remaining performance work are tracked separately in the checklist.
