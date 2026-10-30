# Pinned native governor build-policy closure

## Source composition

`CompileOriginalGovernorBuildPolicy` binds the active original strategy to `Governor::GetBuildListRecord`, `ComputeDesiredUnits`, `GetMatchingSequence` and `ComputeNextBuildItem` policy:

- All ten BUILD_UNIT_LIST ordinals, ordered unit references, five conventional support percentages, four special desired counts and three garrison counts.
- Native transport/settler production thresholds, including active inherited/overlaid values and signed in-range desired counts.
- All admitted BuildListSequence records in native per-kind order, ordered elements, compound flags and distinct absent vs present-empty building/wonder lists.
- Active ordered city sequence rules, signed32 priorities, native criterion precedence, optional Top/Bottom presence and fallback-only Default semantics.

Required missing optional getters/list references are errors, not uninitialized values or arbitrary record0. A runtime RED caught the new binder borrowing DB0 for an empty rule program; AI-012 requires explicit no-choice there. Another runtime RED caught rejecting signed desired counts before the existing source arithmetic could handle them. Both are fixed. Presence-bearing Record/Float flags are distinguished from bare Bit flags; the initial raw HasFlag mismatch was fixed rather than treating list references as absent.

Derived effective records now retain their original catalog hash without modifying pinned catalog/runtime bytes. A cross-program runtime RED proved that a foreign effective strategy could otherwise borrow this binder's program pin. Composition rejects that substitution. Getter outputs own their nested lists/threshold pointers; no caller can mutate pinned policy by editing returned values.

`ChooseCityBuild` closes this static program into the native existing category/item selector. Pinned sequence elements, role policy and production thresholds replace caller ad-hoc static values. Demand, own ranks, economy, full-cell facts and build eligibility remain explicit producer inputs; this method does not pretend those complete forecasts already exist.

## Actual ordinary command bridge

`PlanOwnedGovernorProduction` handles the source NORMAL EMPTY-QUEUE branch using actual current owner-only `ProductionOptions`. Revision, city ID, rules hash, append operation, catalog identity, kind and item identity must agree. It serializes the exact advertised ordinary ProductionItem, not invented prices/effects. Unavailable eligibility stays unknown; an unadvertised type yields no command. Existing queues are left alone. First-turn-of-war queue clear/replacement is deliberately not silently emulated by appending.

A real compiled-rule fixture combines admitted source policy -> sequence -> typed maximum-deficit Defense U0 choice -> actual eligible5-cost item -> ordinary queue-production -> canonical restart. Bad owner-city mechanics reject, queued item/cost survive, no units/gold/stored shields are invented and no RNG is drawn. Stale/foreign/replace eligibility, missing options, unadvertised choices and duplicate normal scheduling are rejected/skipped appropriately. This bridge makes suggestions; only ordinary authority inserts queues. No source desired-count debit or private work sequence occurs merely on planning.

## Original stale-role finding

AI-047 records `FillEmptyBuildQueues` reusing list_num across cities while final defense fallback leaves it unchanged. Typed `ProductionChoice.Role`, including explicit Defense fallback, avoids carrying that stale role. The subsequent [accepted build ledger](retail-ai-accepted-build-ledger.md) now consumes tracked normal insertion receipts into shared typed desired counts and ordinary work CAS. Full native city-loop/deferred failure/first-war chronology remains unfinished; this document does not label a bare queue command as that coordinator.

## Selected installation and scope

The opt-in read-only original-schema cohort verifies default support.15/defense.4/garrison1, both production thresholds.25, the literal eight-entry defense list, default sequence ordinal8 and25 ordered elements. These are selected data identity/source-backed fixtures, not independently authenticated vendor assets or binary traces.

Missing-API RED -> GREEN, scoped source review and immutable ownership/closure cases cover synthetic inheritance/overlay, all roles, record/element order, compound bits, bound presence, native choice roles and source malformed/missing/empty/cancellation cases. Full source economic forecasts, owned dynamic input producers, complete native build city-loop/failed-command/first-war ordering, population/public works/trade/endgame and activated full governor/controller remain unchecked. Independent retail execution verification remains deferred.
