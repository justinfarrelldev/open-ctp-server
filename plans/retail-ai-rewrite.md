# Retail CTP2 AI rewrite (no privileged knowledge)

## Contract

Replace the heuristic controller with the released CTP2 AI, except documented safety and anti-cheating deviations. Do not label the current heuristic planner or a navigation optimization a retail-AI port. No unchecked item may be represented as complete.

Reference: `ctp2/ctp2_source_code/ctp2_code/{ai,robot/pathing,gs/gameobj}` and released `ctp2_data/default/aidata`. Preserve pinned old saves; new decision policy and durable AI memory require explicit versioning. No wholesale replay of UI/network callbacks, raw pointers or wall-clock-dependent decisions.

## Independent-verification exception

The user has explicitly deferred independent retail verification. Original-binary traces and vendor provenance certification are not completion gates for this implementation. They must remain labelled deferred/unverified, not checked as proven. Source-backed Go acceptance, authority/privacy, deterministic replay/restart, legacy pin compatibility, full test/race/vet/freeze/hook gates and implementation of every listed subsystem remain required. Do not spend implementation effort on further Wine/reference-binary probing unless the user reopens that work.

## Required subsystem inventory

1. Retail AI data: Goals, strategies (including GoalElement/MaxEval/MaxExec), personalities, build-list sequences, diplomatic interactions/proposals/threats and all referenced numeric coefficients. Validate references and preserve record order.
2. Player-relative indexed world: live observations, last-seen memory, unknown cells, unit detection, own objects, observer-authorized diplomatic intelligence. Canonical indexes remain outside controller input.
3. Navigation: indexed neighbors, reusable search storage, priority queue, retail movement costs/heuristic/order, armies/transport/air/refuel/trade/roads and path failure recovery. Unknown geography must not be queried to improve heuristic or route ranking.
4. Maintained vision: reference counts per source, local updates, occlusion, detection, terrain/effect changes, radar, safe rebuild/restart, explicit pre/post observation boundaries.
5. Map analysis: observer-relative threat/value grids, empire/continent summaries, settlement ranks, piracy and trade analysis; no global foreign-army census.
6. Goals/agents/squads/plans/scheduler: retail priorities, pruning, matching, strength, recruiting, rally, execution, invalidation, movement failure and turn completion.
7. Governor/economy: government, sliders, readiness, research, build-list queues, garrisons, gold/rush buying, goods trade, roads and public works, endgame.
8. Diplomacy: persistent regard, motivation/personality/strategy state, proposal/counterproposal/threat/reaction and agreement events, known versus unknown intelligence.
9. Opportunity actions: bombardment, refuel, transport, escort, special attacks, space and endgame actions; normal authoritative command validation.
10. Runtime/persistence: resumable versioned AI turn work, complete retail action sequence rather than old one-action heuristic budget, idempotent commands, restart/RNG equality, fair inter-game scheduling, cancellation and observer-safe diagnostics.

## Tests first and evidence

Before each implementation, write and execute its failing tests. Before replacing the decision policy, complete the entire source-backed decision-policy acceptance suite and source/deviation audit. Independent-original-execution comparison is deferred by explicit user instruction. Existing authority/privacy/replay tests that already pass must stay green; do not deliberately sabotage them to claim every test fails. Compile-time missing-API RED is distinguishable from observed runtime assertion failures.

Every case must state a purpose, source function/data record, fixed input including seed/turn/memory, exact expected result, and permitted deviation if any. Sources must justify direct outcomes and larger scheduler/diplomacy/whole-game acceptance scenarios. Independent retail reference comparison is deferred; source-based scenarios must not be presented as independently verified parity. Comparing a new port against itself is not parity evidence. Comparing navigation against the server's previous implementation is a compatibility oracle, not proof of full retail parity.

Test families: data closure/order/malformed input; world knowledge/noninterference; navigation/costs/ties/first move/armies/stacks/ZOC/transport/fuel/wrap/unknown cells; vision overlap/movement/death/capture/terrain/stealth/radar/rebuild; goal lifecycle/pruning/matching/rally; governor economy and exact turn cadence; diplomatic event chronology; opportunity actions; complete multi-action turns; durable restart/replay/conflicts; RNG streams and consumption; terminal cleanup; long seeded games and huge-map allocation/work bounds.

## Execution order

1. Inventory source/data/dependencies and record cheating/safety deviations in top-level `RETAIL_CTP2_AI_FLAWS.md`.
2. Build justified tests and safe indexed navigation foundation, leaving current decisions unchanged until policy acceptance exists.
3. Add complete retail data projection and versioned memory. Write source-backed policy acceptance tests before implementing replacement decisions. The independent reference harness is deferred.
4. Implement observer world/maintained vision and audited map analysis; then goals/scheduler, governor, diplomacy and opportunity actions against RED fixtures.
5. Switch only fully supported versioned new games to the retail controller; preserve old pinned policy/replay behavior and negotiate client-visible consequences.
6. Full source review, server replay/state/event/RNG equality with declared exceptions, all tests/race/vet/freeze/hooks, huge-map offline and safe live acceptance. Original-binary comparison remains deferred. No universal or exhaustive claim from test count alone.

Checklist: [status](checklists/retail-ai-rewrite.md).
