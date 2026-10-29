# Versioned shared native flat-party execution

## Source defects excluded

AI-043 is source-backed: `ArmyData::ThrowParty` checks/enqueues MAX_PARTY_COST, while generic `ExecuteOrder` separately checks/deducts the order Gold. Both released values are500. At balance500 both checks pass but the second subtraction reaches `Gold::SubGold`'s assert/clamp; at1000 both charges consume1000. This port chooses one shared flat500 payment for the matching released profile. It does not reproduce the duplicate callback or invent an AI wallet.

AI-044 is excluded in the new typed binding: missing/mismatched event/order/command references error rather than falling back to record0/MOVE. Party is the first bound ordinary execution body; other native event bodies remain unfinished.

## Pin and authority

Optional `order_bindings_version` / `order_bindings` declare an explicit command -> pinned original execution-order association. The initial binding supported the audited `throw-party` / ORDER_THROW_PARTY / ThrowPartyOrder shape. The registry now also supports [embassy](retail-ai-shared-embassy-order.md), always through a separate explicitly saved binding: a party-only v1 pin does not acquire new embassy semantics. Gold and Move come from that ONE order record; no duplicated price field or second MAX_PARTY_COST charge exists. Raw MAX_PARTY_COST presence is retained, and a new explicit original-order import activates this binding only when that maximum and its order price agree and native action-history semantics are available. Missing or differing representations are not guessed/summed.

The new immutable binding is independently versioned. An old saved pin containing original orders but no binding still uses its exact old ordinary party behavior (100 gold). Default legacy imports do not silently acquire native execution policy. Current native bindings are projected as owned public rule metadata.

The existing ordinary `throw-party` command is used for **both human and AI actors**. Its normal ownership, ability, adjacent foreign city, peace and target cooldown validation remains authoritative. A bound native command checks actual FIRST_MOVE/current threshold/used-special/fought readiness for ALL current top-level army members (source ExecuteOrder guard), pays one pinned gold fee, clamps movement after deducting order Move, and records the actual used-special/first-move facts. Readiness threshold and actual order Move price are distinct. No new AI-only permission, cost adjustment, resource store, RNG draw or bookkeeping command is introduced.

Carried actors and fuel-limited special actors are explicitly unsupported by this initial nonfuel flat-party body: they reject without mutation rather than receiving free fuel or an invented crash/refill sequence. Cargo execution, other event bodies, variable fees and full controller activation remain open.

Viewer advertisements use the same pinned price and current owner readiness, including the native FIRST_MOVE zero-MP case. That allowance is not granted to unrelated legacy special actions. Foreign private readiness is never needed/exposed. Non-party units short-circuit before any native price scan.

## Tests and review

- Missing-API RED -> GREEN for typed versioned execution binding, exact event/command/order references, raw maximum presence, legacy omission, missing/unsupported/ambiguous shape rejection and source-cost agreement.
- Genuine command runtime RED -> GREEN: one500 payment instead of legacy100/duplicate1000; unfunded499, spent/fought/unknown actors and unsupported fuel reject without partial effects; first-move zero MP and threshold150/order Move200 clamp correctly.
- Human and AI ordinary command acceptance both charge500 once at balances500 and1000, spend actual movement, preserve RNG domains and canonical restart equality. Legacy absence retains100 exactly.
- Actual compiled rule -> real owner viewer -> native order pretest -> ordinary command -> canonical restart -> fresh native NO_MOVEMENT result. Initial1000 becomes500, movement300 becomes200, source used-special becomes true, stale pre-action contexts reject.
- A follow-up source audit found the distinct all-army guard: a ready diplomat with a spent/unknown escort can have native TestOrderHere OK but cannot ExecuteOrder yet. Genuine command/UI runtime REDs and missing observer field RED are fixed. All-top-level readiness is a separately prepared observation; ordinary execution/advertisements respect it, and only the actual acting member pays Move. One canonical-unit pass avoids per-member full-world lookups; viewer member readiness is computed once per party unit, not per target city. Foreign private member statistics cannot influence it.
- Public version/price/readiness advertisement tests cover exact500 affordability, legacy100 behavior and unknown action-state versions. The latter exposed/fixed an actual unsupported-version trust bug.
- Fixture correction, not a mechanics defect: the first real compiled-viewer fixture omitted required native unit domain/movement/strength/armor; strict runtime admission correctly rejected it.

This closes the scoped flat-party shared authority path and AI-043 duplicate-charge exclusion, not the complete native event catalog, cargo/fuel actions, diplomatic controller, source phase graph or full-game parity acceptance. Original-binary verification remains deferred.
