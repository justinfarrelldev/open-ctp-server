# JSON scalar-field and exact-type transform preparation

This is representation work only. No game mechanics, admission/factory/work-CAS,
projection/privacy, callbacks, canonical validation or second Apply validation are
removed. No gameplay value is cached.

`jsoncopy` already copies ordinary structs wholesale before repairing fields for
JSON semantics. For statically ordinary string/float fields, the destination is
therefore already correct when the source is valid UTF8/finite. Type-only plans
now identify those fields and avoid obtaining another destination reflection value
and recursively dispatching a codec/type for the same copied scalar. Ignored and
omitempty fields still normalize first (including omitted negative zero). Invalid
UTF8/nonfinite/custom codecs retain original normalization/errors; custom/model
transforms never take the scalar shortcut.

`NewTyped` owns an exact structured-type→pure-transform map. It removes the need
to invoke a universal model-transform callback for every unrelated scalar. General
`New` retains its old contract; scoped scalar/collection transforms are rejected
instead of approximated. Owned-state copying now declares ONLY RulesPin's existing
representation transform. The same compact-definitions/UTF8 behavior still runs,
and all nested genuine codecs, pointer/addressability, map/interface/time, >2^53,
nil/omission and ownership semantics remain.

## TDD, measurement and scope

`.git/verification/copy-scalar/` retains runtime REDs for unprepared scalar fields
and a universal callback still present in typed dispatch; GREEN/refactor races x3.
Frozen original recursive copier, complete JSON oracle edge cases, transform-map
ownership/invalid-type tests and804,965 differential fuzz executions verify output,
exact error type/text, signed zero, ignored fields and codecs.

A128-row five-string/two-float microbenchmark compares both implementations in one
binary, using the same generic wrapper: normal38.1–39.4us→13.6–14.0us, allocation
count unchanged6 and bytes13,688. Matched-wrapper race measurements improve
400–423us→158–163us at the same6allocations. Early separate-process normal runs
overlap/regress and an early unmatched-wrapper race run had different allocation
counts; all are retained, not hidden. This is a kernel result, NOT whole-
turn/request/9800-map acceptance or a new allocation reduction claim.

Fresh unchanged2050-negotiation/>4096-event restart race histories STILL exceed
the required45s both before and after this work. No deadlines, histories or
assertions changed; no full AI-race claim. Fresh partial45s CPU profiles show
copying4.50→3.66s and owned-state3.35→3.07s, but incomplete profiles are NOT equal-
work whole-history measurements. The rejected exclusive-decoder normalization
experiment remains absent.

All548AI top-level tests pass normally23.418s. Exact original inventory shards
cover all547AI race tests OTHER than the retained failing long history, with no
skips; disposable TEMP SQL is configured. Relevant owned/canonical/decode/work/
queued engine races, full shared copier races, visibility/events/http unit races
and differential fuzz pass. Broader combat/source/cell races,35actual HTTP
battle/archive/history SQL leaves, vet/build/working688freeze pass. Normal-hook
scoped publication verifies all559committed source hashes from Git objects while
preserving separate index/working scopes and unrelated entries. No hook bypass.

No original CTP2 defect is involved and no source/client/live assets changed.
Remaining complete AI/combat/default/fullgame/9800whole-turn and history timing
requirements are not checked off by this component.
