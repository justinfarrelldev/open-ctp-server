# Protected source-key length preparation

The canonical-state decoder's one-sided protected-key absence proof now prepares
immutable candidate groups by byte length from its SAME complete live raw-guard
root/child key inventory. EqualFold already rejects every differently sized key;
the new plan merely avoids those unrelated comparisons. A refactor uses standard
bounded `binary.LittleEndian.Uint64` reads to check eight ASCII high bits together,
plus an ordinary backslash search and checked tail, without unsafe aliasing. No
request/game values,
actor/world/source/work-CAS/factory decisions or callback permissions are cached.

The predicate still rejects every escape/non-ASCII byte anywhere, scans the same
quoted tokens in the same order, handles malformed shapes identically and compares
case-insensitively within the exact candidate group. Successful COMPLETE typed
state decoding is still required before omitting unrelated raw guards; all uncertain
and error cases retain original raw-first guard/error ordering. Full state validation,
ownership/normalization and second post-verifier admission remain unchanged.

## TDD and component evidence

Runtime RED work budget compared ordinary tokens against all unrelated-length keys;
GREEN limits candidates to exact length and removes over75% unrelated comparisons.
A frozen prechange predicate compares every protected key in root/nested/value and
uppercase positions, unknown lengths, malformed strings/objects, Unicode/escapes,
every high byte128..255/escape at24 word/tail alignments (also outside tokens),
16 concurrent readers and7640 initial+5317 post-refactor differential fuzz executions. Existing source-key
full-decoder/error/shape/codec tests pass with real source installation, no skips.

Three150ms samples on the same process/kernel (0allocations/op; one race reference
sample reported2B/op, other reference and all prepared samples0B/op):

| workload | previous | prepared |
|---|---:|---:|
| 8 repeated token groups, normal |1.79–2.65us|.559–.653us|
|128groups, normal|26.8–31.3us|7.91–8.55us|
|9800groups, normal|2.05–2.19ms|.611–.691ms|
|9800groups, race|24.3–26.9ms|3.44–3.81ms|

These are TOKEN-scanner component fixtures, NOT9800-cell requests/whole turns.
Current unchanged2050-negotiation/>4096-event race STILL exceeds its original45s
limit after BOTH length-only and word-ASCII changes; latest profile45.15s wall/
35.69s CPU attributes.20s direct cumulative to this predicate (.81s previously),
with different host load/total work reached, NOT a measured whole-test speedup. No deadline/history/assertion/safety waiver or full AI/
performance/combat acceptance is claimed. Profile/logs/benchmarks are retained under
`.git/verification/source-key-length`; broader gates and coherent publication must
be completed and recorded before the bounded checklist is closed.
