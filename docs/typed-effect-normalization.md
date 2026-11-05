# Typed effect normalization

This bounded performance change replaces only engine `normalizeEffects`'s
reflection-based `sort.Slice` with `slices.SortFunc` and string `cmp.Compare`.
The key remains exactly Effect.ID. Effects are not removed, coalesced or re-sorted
by kind/value, and the original equal-key permutation is retained, not replaced by
an invented stable sort. No effects, codecs, state validation, raw guard, source/
actor/work-CAS, RNG, receipt, callback, cache, normalization call or second
post-verifier admission is skipped. Go1.23 already supplies these stdlib APIs.

Runtime RED: the original and actual effect normalization each allocated3 times.
GREEN: actual0 vs original3 (race x3). A frozen original comparator checks ascending,
reversed, duplicate and patterned keys at lengths0/1/2/12/49/50/51/100/1024,
including distinct payloads to detect equal-key movement. Differential fuzz
executed20,146 inputs in5s, preserving the entire original permutation. This is an
allocation/kernel result, not a whole-turn or universal wall-clock improvement.

Fresh unchanged2050-round diplomacy history/profile still fails its45s race bound.
A separate exclusive-fresh-decoder normalization prototype saved185 allocations
(1421→1236 in its race kernel), failed its unchanged15% budget and did not pass the
full history. It was completely backed out, including its new API/test; its logs
and experimental text remain only under `.git/verification/diplomacy-history-current/`.
No borrowed/cached graph is normalized in place by this published change. No
existing history/assertion/deadline was shortened, removed or weakened.

Evidence under `.git/verification/effect-sort/` and the baseline directory above:
- Focused original-oracle/allocation races x3 and differential fuzz passed.
- Relevant engine canonical/decode/owned/combat normalization races passed31.294s.
- Full visibility/events/http unit races passed22.161/1.088/1.104s; SQL skips in
  that invocation are NOT credited as actual SQL acceptance.
- Full engine normal with the selected installation retains the existing six top/
  seven leaf nuclear original-work-CAS/locked-factory failures. The first run with
  missing installation had additional setup failures; neither is a full pass.
- Actual full2050-round history after this change still45s FAIL, retained in
  `full-history-race.log`. This does not close that gate or whole-AI/default/9800
  full-request acceptance. No original CTP2 defect count or client change.
