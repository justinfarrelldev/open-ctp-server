# Actual owned native special-action readiness

## Source and exclusion

`UnitData::CanPerformSpecialAction` (5802+) checks FIRST_MOVE first, then current movement >= `SPECIAL_ACTION_MOVE_COST`, then not USED_SPECIAL_ACTION_THIS_TURN and not FOUGHT_THIS_TURN. The released constant is 100.0. `UnitData::BeginTurn` (3264+) clears both flags independently of ordinary movement refresh. `ArmyData::AddSpecialActionUsed` (7445+) records the acting special unit; `Fight` (6526+) records every participating attacker and defender, including units that miss.

AI-036 is excluded in the observation producer: cargo readiness is computed from that exact cargo unit's own movement, first-move, used-special and fought history, never the carrier's flags. Full CargoTestOrderHere/order-result/task/controller integration remains open.

## Versioned facts, not new permission

The optional immutable `unit_action_state_version` pin is admitted only for the supported closed version, native movement semantics and a positive supported integer current-action threshold. The raw native double getter is preserved separately: a missing or fractional source threshold cannot be certified from the old lossy integer ordinary-cost projection (100.75 must not become native 100). This version leaves such unsupported threshold profiles unavailable rather than guessing. New explicit original-order imports with an exact supported threshold opt into tracking; ordinary legacy imports and existing saved pins do not. Public rules expose just the version and cost, not the rest of the constants.

Optional canonical `Unit.ActionState` has a version and separately optional used-special/fought booleans. Actual birth or actual turn reset establishes both false, including cargo and space units. A successful ordinary special-action spend or bombard records used-special; an actual battle records fought on both sides. Recording one previously unobserved flag does **not** invent the other's history. Existing units are not reset merely because a save is loaded or projected. Starter, production, ruin and barbarian creation use the same versioned constructor.

Tracking applies equally to human and AI units. It neither changes ordinary command cost/permission nor adds movement, fuel, gold, RNG or a private AI resource store. In particular, native policy readiness is **not** permission to perform an action from cargo, satisfy current target checks, or bypass the ordinary command's actual movement cost. Complete native command/order binding remains a separate unchecked requirement.

Only the current owner receives owned copies of these flags; foreign sight/fog does not receive them. Nil fields retain legacy omission and explicit known false stays false through canonical saves. Execution trials own the nested data, so rejected commands cannot advance canonical flags.

`ObserveOwnedResources` shares its admitted physical army/cargo graph with the per-unit readiness observation, bound to actor/revision/turn/own agent. Missing policy/history remains unknown, rather than ready or spent. Independent native branches may prove a result: first move proves true despite absent history; known insufficient movement proves false when first move is known false; both unspent flags plus sufficient movement prove true even with missing first-move knowledge.

## Verification and review

- Missing-API/field RED -> GREEN: native ordered three-valued predicate, canonical flags/ordinary spend/reset, owner-only projection, actual cargo readiness observation.
- Genuine runtime REDs: missing native movement-policy metadata dereference; action-history reset incorrectly tied to movement/space eligibility; a truncated legacy fractional constant incorrectly certified as the native readiness threshold. Both fixed and regression-tested.
- Real compiled-rule ordinary special commands for human and AI: rejected target leaves original canonical bytes untouched; accepted command spends exactly 100 MP, records only actual used-special, preserves RNG domains, and survives canonical restart without aliasing the caller.
- Real compiled-rule miss-only battle preserves all participants and records fought on both sides. Its intentionally huge **test-only defense** makes the hit threshold zero; no production unit stats/balance change.
- Tests cover native first-move precedence (even zero MP), inclusive 100 threshold, spent carrier/ready cargo and the reverse, unknown history/policy, strict versions/costs, canceled input, foreign noninterference and output ownership.
- Fixture corrections were not production bugs: public rules use a selective DTO rather than RuntimeRules constants; the synthetic movement fixture initially lacked terrain closure; raw RNG slice order differs from canonical order and is now compared by domain; a zero-attack fixture was correctly rejected as unable to fight; canonical restart uses the actual decoder API.

This is a production fact/authority increment, not completed scheduler, rally-pass, order-test, cargo execution or activated retail-controller acceptance. Independent original-binary verification remains deferred.
