# Retail AI allocation algorithms

`internal/gameplay/ai/retail` contains Go-only, projection-independent arithmetic and an immutable allocation-phase kernel. **It does not activate a retail controller.** The authoritative driver still uses the old heuristic policy. Complete goal generation, map analysis, execution/transport/failure lifecycle, governor, diplomacy and durable controller memory remain open.

## Source-backed behavior

Reference root: `ctp2/ctp2_source_code/ctp2_code/`.

- `ai/strategy/squads/squad_Strength.cpp` and `goals/Goal.cpp`: strength addition/subtraction, force matching, the attack/defense/transport **OR** comparison, satisfaction requiring at least one committed army, and contribution to still-positive agent/transport/attack/defense/defender/ranged/ranged-unit deficits. Value/bombard alone do not admit an army. Do not conflate the contribution and satisfaction predicates.
- `agents/ctpagent.cpp` and `gs/newdb/GoalRecord.h`: exact class bits/army characterization; special and sea armies cannot claim city defense. Squad compatibility uses the union class and requires all goal mask bits.
- `goals/ctpgoal.cpp:Compute_Raw_Priority`: retain double threat terms versus float32 enemy/allied/power terms, distance/choke/exploration/settlement weights, truncate-before-threat-bonus order, and source bounds. For example, the literal 29/100*100 enemy term yields 29 in the source float32 calculation, while the double threat term truncates to 28.
- `Compute_Matching_Value`: source pretest/incursion/garrison/continent gates, obsolete/trespass bonuses, ETA/time truncation and no-cargo/air/capacity distinctions. Facts must already contain the correctly selected destination, including any transport retargeting; this function does not invent it or query canonical information.
- `scheduler/Plan.cpp`: average only bids greater than BAD, truncate signed averages toward zero, stable-sort agent bids, skip used/non-executable armies and stop when satisfied. Availability does not change the plan average.
- `scheduler/scheduler.cpp`: source evaluation-budget pruning (the computed max_exec is not used by Prune_Goals), matching-value order, unique commitment, and rollback of exactly one highest raw-priority nonincremental undercommit. Cross-type rollback ties use the goal database ordinal, not strategy-array order.

`Allocate` accepts an already reconciled goal/squad/bid snapshot. Retained plans include their complete stable agent-match order. Existing plans can remain at BAD utility; only new plan admission uses the >BAD threshold. First-war/barbarian reset and committed armies needing orders release the appropriate previous commitments. Demand survives matching passes only when a strictly higher raw priority replaces it; a new Prepare_Matches phase starts with nil demand. Results own all arrays, are reproducible after JSON reconstruction, perform no IO and consume no RNG. Cancellation/data errors return no purported completed allocation.

Allocation structures alone are **not** a versioned persistent AI-memory protocol. The separate [execution/checkpoint coordinator](retail-ai-execution.md) now implements completion/failure/transport status transitions and restartable scheduler-component state. Neither component performs full squad-change reconciliation, task bodies/pathfinding or authoritative commands. The caller must derive every fact from its authorized projection. A fact-only kernel is not proof that a future producer is privacy-safe; that producer still needs its own noninterference suite.

## Safety and evidence

`RETAIL_CTP2_AI_FLAWS.md` records checked numeric conversion/averaging, invalid-plan termination and explicit stable creation order instead of compiler-specific pair comparisons. No fixed new action budget, highest-bid substitution, unsigned goal-limit clamp or greedy release of every undercommit is introduced.

Arithmetic/allocation tests were written before the APIs (compile-time RED). Review added historical BAD-plan retention, stable historical ties, database-type order and multi-pass demand tests before their implementations. Admission-cancellation, incomplete historical order and signed-value regressions also produced runtime RED. Source-justified literal outcomes are not an independent executed retail oracle, authenticated default strategy values, or complete turn-by-turn parity evidence.

Temporary RED logs: `/tmp/ctp-retail-ai-{allocation,cancel,history,demand,history-admission}-red.log`. The normal package/race/repository/vet/freeze gates remain required. See [the honest full-replacement checklist](../plans/checklists/retail-ai-rewrite.md).
