# Source rally-pass execution chronology

## Source policy and safety corrections

`CTPGoal::RallyTroops` copies the historical committed-agent list, selects the same full/partial partner class before distance/first-list ties, groups co-located armies, otherwise asks the primary movement body then a qualifying reciprocal movement body, promotes that partner to the temporary-list front, and advances the ORIGINAL primary iterator. Promoting B while processing A in [A,B,C] therefore continues at C, not B or the new list head.

The immutable resumable `retail.RallyPass` now coordinates this entire temporary-list pass. It yields identity-bound whole movement/group body requests before later source pairs. Explicit body failure terminates the pass; unknown geometry/gates do not invent success. Source `Execute_Task` checks expense BEFORE rally permission, even when rally completion is already true: known expense means failure, unavailable expense blocks a later success/permission skip. A production-wrapper source reread found and fixed the earlier Go component's incorrect successful expense skip (a Go integration bug, not an original CTP2 defect). Complete original logical slots (including explicit dead slots) are required rather than treating missing data as deaths. Dead slots skip; an exhausted but still-incomplete pass is not goal-ready.

AI-040 corrected completion/partner primitives are reused. AI-041 exclusions are applied to control flow: already-complete full positions yield no forced move, fresh co-location hands off to grouping rather than replaying an old reciprocal, and legitimate reciprocal destinations use the primary's CURRENT observed position. Countermove eligibility retains the source pre-body current-MP decision; an issued command is not itself a resolved body outcome. Group success requires fresh target/source counts and positions: the second logical slot is dead only for a full merge, otherwise the capacity-safe remainder stays live (AI-046). The ordinary owned grouping body separately proves exact unit membership.

Native permission/expense gates are supplied by the observer planner. After expense has passed, exact independent permission/completion skip reasons do not inherit irrelevant estimated completeness; a review runtime RED fixed that confidence error. Known estimates stay labelled. Requests and transitions own their slices/headers, consume no RNG/IDs/resources, and perform no canonical world lookup.

## Durable protocol component

The bounded versioned codec binds game/player/turn/pass, rule/catalog hashes, parent task and public geometry. Pending action identity/serial/destination is stable across restart. Exact duplicate body receipts are idempotent; conflicting receipts error. Current frame revision cannot rewind or omit original slots. Strict schema/digest/canonical-byte/size/reference/stage/serial validation rejects malformed and rebound checkpoints.

Historical cursor progress is explicitly recorded. Decoding replays the source linked-list iterator/promotions using indexed links in LINEAR node/advance work, not repeated roster copies. A10,000-slot regression bounds replay work and preserves the exact B,A,C... ordering. This is a source component checkpoint, not a cryptographic authentication signature or a substitute for accepted-command work transactions and physical body proofs.

## Actual authority scenario

A real compiled viewer/owned eligibility frame drives the pass through:

1. One ordinary affordable two-cell army move, spending200 MP per moving member.
2. Fresh actual co-location, with NO obsolete reciprocal move.
3. The existing native reverse grouping body's four ordinary leave/join commands.
4. An ordinary terminal pass carrying completed protocol progress plus actual child task cleanup.

Every command rejects bad mechanics without progress, rejects stale work CAS, and reloads canonical state. The protocol and physical grouping checkpoint are resumed after every command; partial grouping cannot resolve the pass early. Actual final membership/position, unchanged grouping-only MP/fuel, no RNG advantage and durable ready/cleanup state are checked.

**Scope boundary:** that original scenario deliberately uses a clearly named TEST-ONLY opaque protocol envelope alongside the production owned grouping component. The subsequent [production owned rally pass](retail-ai-owned-rally-pass.md) implements logical-slot/physical-alias reconciliation and root-domain/reservation/transition integration with actual command/restart cases. The subsequent [capacity-safe correction](retail-ai-rally-capacity.md) also preserves the actual surviving source after a bounded reverse prefix and excludes audited AI-046 corruption. Complete garrison-cache/native executability cadence and all transport/space/retained-path variants still need the running task/scheduler/controller integration required by unchecked broad items. Neither scenario proves whole-controller parity or independent retail traces.

## Test methodology

Missing-API RED -> GREEN covers the pass and strict codec; runtime confidence RED -> GREEN covers irrelevant estimates. Literal source cases cover temporary promotion, historical/dead-slot iteration, current reciprocal vs co-location, three-agent sequential grouping, first/full/partial ties through the existing selector, complete skips, source body failure, explicit unavailable gates, incomplete pass exhaustion, checksum/identity/grid/task/cursor/pending corruption, output ownership and cancellation. Independent original-binary verification remains deferred.
