# Native Army/Cargo order-test results

## Source policy

`gs/gameobj/ArmyData.cpp:TargetValidForOrder`, `TestOrderHere`, and `CargoTestOrderHere` are now represented by bounded, pure Go kernels plus an immutable current-own-snapshot tester. `TestOrder` is the source same-position wrapper; it does not mean full ordinary order execution.

The native target predicate first combines city/army presence bits, then switches on the **entire** target bit mask. Explicit None is different from an empty mask. Compound flags are not silently expanded into independent OR branches. City flag names do not by themselves check city ownership. Special/settler/trade target types consult the native first army unit; missing first-unit knowledge must not be reconstructed from sorted partial/visible rosters. Target checks are policy pretests, not ordinary permission.

The army variant retains the ordered teleport self-target suppression, range-zero current-site predicate, attack/special-own-tile gates, transport replacement of BOTH earlier target predicates, target-only CanEnter, ranged NeedsTarget, adjacency, gold, then acting-unit readiness. The cargo variant intentionally differs: ranged same-position NeedsTarget precedes target rejection, range-zero CargoCanEnter applies, and no army-only current-site/teleport/adjacency/transport override is invented. AI-018 nullable cargo iteration and AI-036 carrier readiness are excluded.

All six source results are preserved: OK, ILLEGAL, LACKS_GOLD, NEEDS_TARGET, INVALID_TARGET, NO_MOVEMENT. The source `ExecuteOrder` separately guards `ArmyData::CanPerformSpecialAction`, which requires ALL top-level members ready; this is deliberately different from an any-eligible-ready capability pretest. Prepared results expose `AllTopLevelReady` separately, retaining unknown member history. Neither field is whole ordinary command permission. A later actually ready valid actor wins over an earlier spent actor. A complete empty direct cargo list is illegal; missing individual capabilities/readiness remain unknown. An enum-vector evaluator preserves independent agreeing branches without exponential enumeration of unknown observations.

## Actual owned facts

`NewOwnedOrderTester` prepares one identity/rule/catalog/revision/turn-bound admitted own army/direct cargo graph. It owns public native order flags/ranges, static unit ability profiles, actual per-unit readiness and actual owner gold. Queries do not rescan the map or empire. Native readiness uses the original current-action threshold, **not** the order's Move price; neither querying nor bidding spends resources.

Public sparse geometry is prepared once, preserving world origins, wrapping and source eight-neighbor/same-position checks. Missing geometry is unknown; it is not zero distance or proven nonadjacency. Contradictory known same-position target observations are rejected. The planner cannot accept caller-supplied gold, actor abilities, readiness or geometry.

[Prepared observed target production](retail-ai-observed-order-targets.md) now supplies current city/known city-absence, positive detected/own army presence, independently known foreign-city attack ownership and current territorial ownership. Missing first-unit/hidden army-absence/native trade/DB-improvement/entry/load facts remain unknown. Callers may still supply separately authorized target/entry/load facts, but should not invent them. Their envelope binds game/actor/rule/catalog, revision, turn, agent, order, target and mode. Stale/foreign/rebound envelopes fail. This component does **not** claim the remaining target/entry/load producers or the whole ordinary execution catalog are complete.

Native order results feed the existing actual bid pretest through a separately owned enum pointer; an unknown enum stays nil. A [separate source rejection predicate](retail-ai-order-bid-knowledge.md) can still prove the exact allocation bid decision when every possible enum agrees, without inventing target/readiness/gold or an exact enum. A real owned NO_MOVEMENT observation passes the native capability bid, as the source requires, without gaining readiness or command permission. Full target permission, command budgets, movement/fuel, gold spending, cargo action authority and task outcomes remain ordinary mechanics/controller responsibilities.

## Tests and review

- Missing-API RED -> GREEN for exact target masks, native six-way result chronology and prepared actual own order testing.
- Direct source-ordered Go control-flow oracle checks 65,536 all-known gate/actor/policy/mode combinations against the independently structured vector implementation. Literal tests separately fix all six expected enum outcomes, target bit semantics, unknown independent branches, transport precedence and army/cargo differences. These are source-backed component tests, **not** independent retail execution or full controller acceptance.
- Actual static capability/current readiness/treasury cases: Gold250 equality vs249; missing treasury; spent carrier with ready cargo and reverse; no ability borrowing; actual empty cargo; missing legacy native traits/history; NO_MOVEMENT -> allowed allocation bid.
- Identity/revision/turn/mode/pinned-order rejection, origin/wrap/missing geometry, same-position contradiction, foreign private-stat noninterference, caller input/output ownership and concurrent immutable queries.
- Public goal/order binding negative-range runtime RED fixed. All40 selected original goals bind their admitted order target/range/teleport policy.
- Prepared sparse query benchmark: public4 vs1,048,576-cell dimensions with the same two authorized cells takes925.1 vs905.4ns/query, both72B/two allocations. Preparation is separate; this is not full-turn/huge-map acceptance.
- Source review also found AI-043: flat party cost is requested by both its handler and generic order completion, despite only separate500 affordability checks. The audit records the chosen single shared native500 payment; the scoped shared party and embassy bodies are implemented through explicit per-command bindings; remaining native coefficient/effect bodies remain open. No private AI wallet or silent legacy cost migration is introduced here.
- Fixture/packaging correction: a production file initially had a `_test.go` suffix and therefore was unavailable to the parent AI package. It was renamed to `retail/order.go`; this was not a native behavioral defect.

No live decision-policy switch, hidden cell census, private AI resource store, task permission or independent trace certification is implied. Remaining source target producers, full task/scheduler orchestration and controller acceptance remain unchecked.
