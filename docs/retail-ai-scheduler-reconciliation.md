# Source scheduler roster/match reconciliation

`retail.ReconcileSchedule` connects successive scheduler-component passes. It is not an activated controller, target producer or task body implementation.

## Source boundaries

Read `Scheduler::{Process_Squad_Changes,Process_Goal_Changes,Add_New_Matches_For_Squad,Prune_Goals,Sort_Matches,Remove_Goal}`, `Squad::{Remove_Dead_Agents,Compute_Squad_Class}` and `Plan::Compute_Matching_Value` in the released C++ source. Persistent goal target validation/settlement duplicate identification remain the caller's separately required source-backed producer, not an inference from IDs in this component.

A fresh frame must provide complete authorized own armies/squads and the complete updated persistent goal roster, pinned RemoveWhenComplete metadata, current strategy budgets and observer-derived sparse bids. Missing owned armies are absent resources; omitted goals must already have been removed by the source goal producer. Incoming historical plans, commitments or demand are rejected. No canonical foreign world/source RNG or independent command authority is available.

Existing squad order survives; dead armies and empty squads are removed. Changed classes discard/rebuild old references, and new squads append in observation creation order. Existing goal IDs cannot rebind to another database type/order; retained creation sequence comes from the previous owned state. Invalid and flagged complete goals are removed without erased-pointer/iterator operations. Unflagged completed goals remain in the roster but are not matched.

Surviving match order and agent bid-tie order remain historical, even if a refreshed viewer army slice is reordered. New/changed squad matches use prior evaluated goals in native type/priority/creation order. The source per-type first-bad bid stops that squad's later goals; the later pruning phase can regenerate all squad matches when a selected goal has no surviving references. These are distinct phases, not a global ban on later matching.

Only surviving, same-squad, same-class, supported historical commitments carry. Source first-war/barbarian ResetPrior and any committed army NeedsOrders still release the entire match. Process_Goal_Changes clears undercommit demand at this boundary; earlier source governor phases must consume the previous cache first. AI-028 excludes all-deaths signed16 commitment decrements and invalid erased iterators. The original later prioritization recount repair is noted, not misrepresented as absent.

## Pass identity and restart

A pending task must resolve before reconciliation. Actor/game/rules/catalog identity cannot change; turn and same-turn pass must progress. Optional `ScheduleIdentity.Pass` makes task IDs distinct across source matching phases in the same turn. Zero is omitted, preserving existing v1 canonical identity/task/checkpoint bytes; nonzero is explicitly persisted and identity-checked. No old game is migrated or decision policy activated. Complete whole-controller phase validation and ordinary-command scheduling transactions remain required.

The API returns an owned immutable next schedule; current and prior arrays are unchanged. Existing bounded checkpoint admission and exact restart reconstruction apply to the result.

## Evidence and limits

Missing-API RED `/tmp/ctp-retail-ai-reconciliation-red.log`; GREEN/review `/tmp/ctp-retail-ai-reconciliation-{green,review}.log`. Tests use fixture actor a/game7/turn12/pass0->1, no RNG, explicit strengths/bids/type ordinals and literal plan/commitment expectations. Cases include dead used/unused/both armies, empty squads, class changes/new squads, per-type first-bad versus later no-reference regeneration, historical ties despite reordered observations, NeedsOrders reset, invalid/flagged/unflagged completion, immutable ownership, pending/stale/foreign/injected-state rejection, legacy pass omission and exact checkpoint restart/task identity.

This does not finish Match_Resources(true) acceptance with real task bodies, authoritative own army/target production, rally/transport movement, complete source call cadence, durable whole-controller memory or whole-game/huge-map acceptance. The checklist keeps those open.
