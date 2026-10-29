# Current observer-native order target facts

`OwnedOrderTester.ObserveTarget` / `TestObserved` now build native TargetValidForOrder/current-site envelopes from their prepared immutable actor snapshot, rather than requiring a caller to fabricate city presence booleans for the shared party/embassy bodies.

The constructor indexes only authorized DTOs: current known city identities/owners, current terrain-backed visible cells/territorial ownership, and positive current owned/detected top-level unit presence. Snapshot game/player/rule/catalog/revision/turn and pinned order/mode/actor remain bound. Queries use sparse indexes, not per-goal map/empire scans. Source full-mask target semantics still run through the audited kernel.

Knowledge rules:

- A current city row proves presence, including own complete city rosters outside current LOS. Stale city history never proves current presence.
- A currently observed terrain-backed cell with no current city proves city absence under the ordinary viewer's complete current-city contract. A geometry-only legacy cell or stale terrain does not.
- A detected/owned top-level unit proves army presence. No detected units never proves hidden-army absence; cargo/space objects do not invent ground-cell armies.
- First IsSpecialForces/GetSettle/CanBeSued traits cannot be reconstructed from a sorted partial visible roster. They remain unknown; foreign private/type changes cannot improve that knowledge.
- A known foreign city independently proves the native attack-owner branch. Missing city owner remains unknown, not foreign; city presence can still be known independently.
- Current explicit tile ownership supplies the native special-own-territory predicate; nil/stale ownership is not neutral or known foreign.
- Native trade-path/DB-improvement, current CanEnter/CargoCanEnter and transport-load producers are still separate unfinished facts. They remain unknown, never zero/false/permission.

Tests first: missing APIs RED -> GREEN; current city vs visible absence vs stale memory; own city without geometry; no hidden army/first-unit census; foreign private-stat noninterference; immutable target/owner copies; canceled/foreign/malformed queries; native independent MovePosition branches. A review runtime RED fixed city presence incorrectly requiring unavailable owner information, with attack ownership staying unknown.

The existing real compiled viewer -> ordinary shared party/embassy -> canonical restart -> fresh spent-pretest scenarios now consume these actual observed target envelopes before and after commands. No manually certified city booleans are needed for those paths.

Prepared observed queries with public4 vs1,048,576-cell dimensions and the same authorized sparse facts take855.7 vs874.4ns, both72B/two allocations; preparation is separate and this is not whole-turn/huge-map acceptance.

This is a current native target-fact producer increment. It does not complete remaining target/entry/load intelligence, goal generation/lifecycle, source task/scheduler/governor/diplomacy orchestration, controller activation or independent retail verification.
