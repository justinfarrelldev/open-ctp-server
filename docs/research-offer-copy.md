# Native research-offer ownership copy

The owned-state copier now has a narrow typed transform for
`NativeResearchOfferCache` and its pointer type. It removes repeated JSON guard
round trips only for values passing **every** original typed condition:
version, nonnil/nonempty equal-length arrays, maximum slot/age bounds, reset
count, enabled count and known last-acquisition pointer. Valid UTF8 last-ID
strings retain their exact values. Every mutable child is copied.

Invalid/uncertain values retain the actual original JSON codec, its first error
and UTF8 repair. Nil pointers stay nil. Raw input decoding, cache/state/rules/
source/actor validation, research choices/acquisition/RNG, original-work CAS,
locked factory and Apply's second post-verifier validation remain unchanged.
This is representation copying, **not research permission or admission caching**.

## Future model safety

A fixed type-only field/tag/type/method inventory disables the shortcut for new
fields, encoders or model shapes. AST body guards require renewed review if the
existing guard decoder or owned clone changes. Neither type metadata nor decoded
cache values establish source authority. Parent callbacks still execute in their
original field order; tests retain a cache value captured between two mutating
parent marshalers, with detached arrays/last-ID pointer.

## TDD and evidence

`.git/verification/research-offer-copy/` retains the runtime allocation RED:
574 allocations for a valid32-slot owned copy versus the new budget<=8 (actual
benchmark5). A frozen marshal/unmarshal oracle tests pointer and value forms,
all original constraints and exact errors, nil/known-empty distinctions,
UTF8/control/HTML characters, slot/age extremes and16 concurrent readers.
Full maximum1,048,576-slot and over-limit arrays are retained:40 exact case/type
race shards use the same45s test/55s outer deadlines. The initial combined
build/test run did not finish and is uncredited, not hidden by weaker limits.

35,172 differential fuzz executions passed. Normal direct pointer benchmarks:

| Slots | Original | Typed | Allocations |
|---|---|---|---|
|32|32.4–33.0µs|194–199ns|520 ->5|
|128|101–104µs|285–291ns|1679 ->5|

Race benchmarks32slots282–295µs ->1.39–1.40µs;128slots~892µs ->2.54–2.60µs,
both5 allocations on the typed path. These are **copy-kernel** measurements,
not request/turn speedups. Full73-top related research/state race inventory,
AI556 normal tops/source/both SQL DSNs and combat127/247 named, delivery19/73,
receipt19/26 races pass without skips.

The unchanged2050-negotiation race **still times out at45s**. Whole9800 requests,
all modes/native Driver/defaults/full games and complete AI/six-issue acceptance
remain open. This is a Go optimization, not a new original CTP2 flaw.

[Checklist](../plans/checklists/research-offer-copy.md).
