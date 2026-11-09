# Retained strategy identity preparation

`NewRetainedStrategy` creates a static identity checkpoint, not an effective
strategy or permission to advance an actor. Previously it deep-copied `Record`
only for its canonical ID, then composed `Strategy(base,nil)` and discarded the
entire result. Native cursor/constructor-policy validation repeats this work.
An actual unchanged three-body source-readiness PostgreSQL race timed out at45s
inside that discarded composition.

## Exact boundary

The private identity lookup checks **both** record and ordinal presence using the
same case-folding as public `Record`, returning only the immutable canonical ID.
No mutable catalog graph escapes. Public `Record`, all effective getters, source
fields, optional masks, generated defaults, merge/overlay order and actual
`Strategy` composition remain unchanged.

For a zero-overlay strategy, the only possible returned composition error is
from its inheritance chain. The identity constructor runs that **same** `chain`
validation, including missing-parent/cycle guards, without materializing fields.
Its checkpoint bytes and errors match the frozen pre-change constructor. This
is not a merge shortcut for callers that actually need an effective strategy.

There is **no new cache**, bound/eviction policy, actor/world observation,
original-work-CAS/factory/admission bypass, or skipped second validation. Existing
immutable program ownership is the only precondition. This fixes replacement
work inefficiency, not an original AI algorithm defect.

## Verification

- Allocation RED133→GREEN within12 for the representative inherited fixture.
- Frozen-reference state/error/encoded-byte comparisons, nil/unknown/case inputs,
  missing private ordinal/parent/cycle controls, independent caller states and
  16concurrent readers; all28 selected actual strategies in both ID cases.
- 27,586 differential fuzz inputs; no changed source files or weakened schema.
- Declared small-fixture benchmark: 59alloc/3,696B→6alloc/240B. Normal steady
  reference3.99–4.19µs versus prepared0.395–0.417µs (one reference12.24µs outlier
  retained); race31.1–43.6µs versus7.92–8.55µs. These are component measurements.
- Same real three-body source-readiness SQL tests, unchanged commands/assertions:
  sequential29.84s, long_turn29.91s, simultaneous30.10s, hybrid33.84s, each under
  the unchanged45s race deadline. No synthetic callback/AI→human/CAS shortcut.
  These are existing source-policy command histories, **not** acceptance of the
  new all-cities readiness leaf as a full owner-year handler.
- All324 current rules exact race tops and all548 AI exact normal tops pass with
  the real required TEMP SQL DSNs, no skips. Combat127/247named, delivery19/73,
  receipt19/26 race regressions; working freeze711, vet and build pass.

The **unchanged2050-negotiation/>4096-event race still fails45s**, and is retained
uncredited. Shards do not prove aggregate timing. Whole9800-turn/four-mode/full
request budgets, eight authentic factory failures, native Driver/default/full
city callbacks and full AI/six-issue completion remain open. No deployment or
live-game executable/pin claim.

Evidence: `.git/verification/retained-strategy-identity/`; preceding failure:
`.git/verification/readiness-all-cities/service-ready-sequential-race.log`.
