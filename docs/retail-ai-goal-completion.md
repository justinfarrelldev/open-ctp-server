# Source observer-relative goal completion

The Go-only `AssessGoalDiplomacyCompletion` and `AssessGoalCompletion` cover the released `CTPGoal::Get_Totally_Complete` predicates, composing existing observer-only invalidity and native effective-regard tests. They are **not** current target/army producers, command/task execution or an activated controller.

## Native policy and chronology

Pinned goal/order/personality metadata supplies target/owner/action flags, protection/watchfulness policy, stored army-target reference presence and order gold cost. Facts are explicit current authorized owner/viewer/intelligence predicates; nil is unavailable, never an actual absent/empty/legal state. Actor-owned diplomacy is a typed decision with relevant estimate labels, not a hidden foreign opinion lookup.

Owner checks retain the nonbarbarian foreign-target gate. Contacted targets try NEUTRAL,COLD,HOT,ALLY alternatives in native order. No selected regard flags means source diplomacy_match=true. NoContact is permission rather than a requirement to remain uncontacted. Good/neutral personality civilian protection applies only to attack/special-army targets with HOT enabled and actual contact; city targets retain source civilian=false. Self/unowned/barbarian exemptions and independent known branches retain explicit knowledge.

Total completion tests invalidity; applicable protection/entry; army-in-city/invisible-special and special-only armed targets; unexplored occupancy; owner diplomacy; exact order-target switch; own gold and watchfulness; then source choke-point ownership/satisfaction and remaining actions. Unknown input cannot certify a negative/positive predicate, but another independent known completion reason can prove completion. Estimated own diplomacy only labels a result where used.

**The choke-point early return is important:** another owner's choke army returns false before later technology/target/action checks, but earlier gold/protection/entry reasons still win. Unknown ownership cannot let a conditionally reached later reason become a known completion. Tests cover that exact branch, not just an unordered collection of booleans.

Remaining action checks cover nuke-technology knowledge, expel home territory/eligible targets, normal target legality except source trade/improvement bypasses, reform/sue/embassy/franchise, bio/nano/convert, source-trade availability, known incite-cost availability/affordability and owned Diplomat nuclear-target reservation. `EntryAllowed` is source actor-level map/treaty entry permission, not one army's terrain movement ability. `TargetLegal` is the source target-level TargetValidForOrder predicate, not selected-agent eligibility (which belongs in bid/task pretests). Completing an entire goal because one unsuitable unit cannot perform it would be incorrect. No target presence/cost is filled from canonical foreign state. Trade/improvement presence predicates must describe the appropriate source city/cell family; full normal command legality is still authoritative.

## Verified source exclusions

- **AI-029:** source remaining franchise turns<=0 cannot mean success: an ordinary unfranchised foreign city initializes -1, while normal franchise admission only rejects actor-already-owning that franchise. Completion uses an authorized known actor-owned franchise/completed action, not this reversed counter guard.
- **AI-030:** a visible expellable intruder is positive ordinary expulsion eligibility, not completion. Keep such a goal; complete only on known lack of an eligible target/another justified reason. Do not reproduce the stale/missing army-level member/pointer dependency.
- **AI-001:** hidden pools, wonder/city fields, unseen occupants/traits and global target-owner intelligence are not available. Producers must supply actual authorized facts or explicit unknown. These predicates do not grant ordinary command permission.

Do not invert source clauses on name intuition alone: `Goal::Can_Be_Executed` already guards the later empty-list dereference. Diplomat::TargetNuclearAttack separately controls reserved direct launches; the completion guard for that owned reservation is preserved to avoid double booking.

## Evidence and unfinished scope

Missing-API REDs `/tmp/ctp-retail-ai-goal-{diplomacy,completion}-red.log`; GREEN `/tmp/ctp-retail-ai-goal-{diplomacy,completion}-green.log`; review `/tmp/ctp-retail-ai-goal-completion-review.log`. Fixed owner gold1000, literal order costs1000/1001, explicit current traits/owner masks, no RNG. Tests cover all action families, army characterization alternatives, choke gating, contact/regard/civilian/default/missing-owner policy, labelled own cache estimates, absent incite cost, strict masks/ranges/knowledge and cancellation. Existing effective-regard and invalidity suites remain green after shared three-valued choice refactoring.

Full actor-bound target memory and current fact production, catalog-to-order/policy binding, actual rally/path/transport/air/special/space task bodies, ordinary command-plus-memory orchestration, source cache cadence and whole-game/huge-map/restart acceptance remain required. Predicate coverage is not full task or retail-controller completion, and is not independent original-binary verification.
