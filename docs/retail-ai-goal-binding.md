# Pinned original goal-to-order policy binding

`CompileOriginalGoalPolicies` binds every admitted original Goal record to the actual public execution-order table under a rules hash and AI-catalog hash. This bridges source schema/data to the existing allocation/invalidity/diplomacy/completion kernels. It does **not** generate targets, bid armies, execute tasks, persist live goals or activate the controller.

`OriginalAIProgram.Records` returns independently owned records in native per-kind database order. The binder retains that ordinal, all13 target bits (including Border/Random), all6 owner bits (including Self), all8 squad-class bits and source NeedsEscort/IsSally/AvoidWatchfulCity/ExecuteIncrementally/NeverSatisfied/RemoveWhenComplete/RallyFirst/NoTransport flags. It projects every raw priority/bid bonus, threat type/bonus, force-match flags and optional protection-wonder identity. Unmapped fields are errors, not silently discarded data.

Every Goal Execute must resolve by case-insensitive ID to a schema-closed original RuntimeOrderDefinition. ID-only legacy tables, absent execution records, unsupported order pins/flags and missing rule/catalog identities fail; there is no invented database0 fallback. Goal/order arrays, optional ranges and policy getters are independently owned. The compiled set retains rules/catalog identities but has no mutable actor/world authority.

Dynamic source inputs are deliberately explicit:

- `PriorityWeights(activeGoalElementPriority)` requires the current strategy's actual priority, not a cached prior overlay.
- `CompletionPolicy(hasStoredArmyTargetReference)` requires source reference-presence metadata; current existence/ownership still comes from authorized facts.
- `DiplomacyPolicy(ownGoodOrNeutralAlignment)` requires pinned OWN personality. Static goal metadata must not silently assume an actor's alignment.

All original order target bits are preserved, even those without individual completion cases. Dropping an OwnCity/MovePosition/etc bit from a compound mask could incorrectly turn it into an exact EnemyArmy/etc switch case. The target-mask type now admits all13 original values, and completion tests preserve the source exact-case versus bit-presence distinction. Unit pretest flags remain in the complete Order descriptor; only the source11 relevant total-completion action bits are selected for that kernel. This is not permission to ignore other flags in bid/task execution.

## Evidence

Missing-API REDs `/tmp/ctp-retail-ai-goal-binding-red.log`, `...-program-records-red.log`, `...-goal-order-mask-red.log`, `...-goal-dynamic-policy-red.log`; GREEN/review `/tmp/ctp-retail-ai-{goal-binding-green,goal-binding-review,program-records-green,goal-order-mask-green}.log`.

Synthetic source fixture patrol/native ordinal0 has Improvement|Border, Self, ATTACK|DEFEND, NoTransport/RallyFirst, threat100/home-distance-50; source priority1234 is supplied separately. Franchise/ordinal1 binds ORDER_FRANCHISE gold250/range1, special-attack threat5000, optional WONDER_ROOT, source completion flags and RemoveWhenComplete. Expel maps the actual EnemySpecialUnit order predicate. Tests reject absent order/legacy/unsupported metadata and verify immutable source collections, caller isolation, explicit dynamic input, hashes and cancellation.

Opt-in selected source cohort: the previously pinned173-record AI catalog and strict45-order runtime admit/bind **all40 Goal records**. Literal selected FRANCHISING cost250/range1/action, WANDER Random/all6 owner flags/distance-enemy-10/MOVE target and PATROL Improvement|Border/NoTransport are asserted. This is source-backed/static pin integration, not independently authenticated vendor data or executable behavior proof.

Map-goal pending/live identity/sequence and merge/checkpoint are now implemented as an [actor-bound component](retail-ai-goal-memory.md). Still required: complete actor-event persistent target history/lifecycle, authorized current goal/city/army/order legality facts, complete priority/bid/strength producers, source target creation/dedup/lifecycle, rally/path/transport/air/refuel/special/space tasks, ordinary command-plus-memory sequencing, cache/strategy/governor/diplomacy chronology, controller activation and whole-game/huge-map/restart acceptance. NeverSatisfied/escort/etc flags being preserved here does not claim those task behaviors are complete.
