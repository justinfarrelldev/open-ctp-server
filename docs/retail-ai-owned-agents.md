# Authorized own army agents and public source classification

`ObserveOwnedArmies` builds native scheduler agent resources from the ordinary actor viewer DTO and public pinned unit data. `ObserveOwnedSquads` refreshes the admitted private scheduler grouping from those resources. Neither reads canonical world objects, produces foreign actual army counts, creates gameplay armies, submits commands or activates the replacement policy.

## Exact public type metadata and legacy pins

Native `ArmyData::CharacterizeArmy`/`CTPAgent::Compute_Squad_Class` need independent static flags that a lossy role/movement domain cannot supply. New retail runtime imports pin optional `RuntimeUnitDefinition.OriginalClass` (`ctp2-2003-unit-class-v1`): Standard vision presence (including repeated/mixed bits), Civilian, capture default/CantCaptureCity, exactly MovementTypeSea (not merely ShallowWater), bombard capability and nuclear presence. Original `.cdb` bits, raw retail records and source characterizations justify these values. They are public rules for humans and AI alike, not hidden owner stats.

Existing runtime definitions with no profile serialize without the new field and compile without inventing one. Unknown present profile versions fail admission. New imports get distinct definition hashes naturally; old saved pins are not migrated. Native owned-agent production fails explicitly for unavailable legacy profiles, not heuristic role/stealth guesses. Cache cloning owns all nested profile values, including real viewer projection tests.

## Own agents, strength and transport

Own top-level units sharing a canonical ArmyID form one source agent. Ungrouped units use an explicit unit namespace; e.g. army:stack and unit:stack cannot collide. Top-level order follows first ordinary own observation; no RNG or generated source IDs are consumed. Loaded cargo is not an independently schedulable agent. Pinned source-record attack/defense/ranged/firepower/shield value plus each current owned unit's HP feed source strength (`Unit::GetAttack/GetDefense` are base-record getters, not combat-context methods), with checked products/sums through the exact double-integer range; source signed32 overflow is not copied (AI-008).

Top-level agent count remains the number of army members. Defenders/ranged-unit counts and attack/defense/ranged/value follow actual contributors. A loaded carrier contributes cargo combat/value instead of adding carrier combat; empty transport contributes itself. Free transport slots are source pinned type capacity minus admitted direct owned cargo, as in ArmyData::GetCargo, not an unrelated per-instance override. Source class uses top-level members, not cargo; sea/special clears DEFEND and any nuclear member resets attack/defense/capture/ZOC/bombard class while retaining EXPLORE/SPECIAL and applicable transport capacity. Civilian classification remains an all-top-level-members predicate.

AI-018 uses **each own cargo unit's HP**, never the damaged carrier's HP, no signed16 cargo-HP narrowing and no null cargo-list dereference. Missing, cyclic, nested, foreign-parent, over-capacity or inconsistent owner graphs fail explicitly. No-cargo is safely empty. In-space own agents retain explicit in-space state, not a fabricated map origin. Full space/transport/refuel task/path handling remains separate.

Owner retained movement orders supply source NumOrders/NeedsOrders behavior. Foreign units, private statistics, cargo and orders are ignored before own-stat admission; they cannot influence the own resource roster. Missing own type/profile/position/member/order references are errors, not silent partial complete snapshots.

## Scheduler squads and execution cadence

A source scheduler squad can contain several gameplay-army agents after rally; it is not the canonical gameplay ArmyID. `ObserveOwnedSquads` preserves prior grouping/agent order, drops absent resources/empty groups, refreshes current statistics/classes/orders and appends newly observed source agents. Old and new arrays are independently owned. Duplicate/ambiguous references, identity keys and top-level count/member mismatches fail.

Prior grouping must come from an admitted actor/game/rules/catalog-bound schedule. `ReconcileSchedule` remains that identity/graph gate; this pure bridge is not a second authority. Execution resets are explicit: new observations supply reset-ready flags; the grouping bridge preserves previous same-pass executable flags unless the caller identifies the actual Reset_Squad_Execution boundary. Repeated same-turn source phases must not blindly reactivate moved agents.

## Evidence and unfinished scope

Missing-API REDs: `/tmp/ctp-retail-ai-unit-classification-red.log`, `...-own-armies-red.log`, `...-own-squads-red.log`. Genuine runtime REDs: `...-own-squads-count-red.log` (count/member conservation), `...-own-armies-type-stats-red.log`, `...-own-armies-type-capacity-red.log` and `...-force-record-stats-red.log` (native record getters versus transient per-instance counters; source review also corrected the existing map-force producer). GREEN/review: `/tmp/ctp-retail-ai-{unit-classification-green,own-armies-green,own-armies-review,own-armies-projector,own-squads-green,own-agents-integration}.log`.

Literal army2 units produce attack18/defense16/ranged3/value30 and two defenders/one ranged unit. Carrier HP1 with cargo HP2/7 produces attack46/defense58/ranged2/value30, one top-level member and one free slot; carrier attack9/value999 are not added. Tests cover independent source classification bits, nuclear override, used order status, namespaced resources, source grouping/reset, empty/dead references, malformed graphs/profiles/overflow, safe wide2^32 strength, cancellation, immutable cache/snapshot values and actual pinned-runtime `visibility.Project -> ObserveOwnedArmies` hidden visible/undetected enemy private-stat/roster noninterference.

This finishes an owned resource producer/bridge, **not** all army combat modifiers/target pretests, mid-action actor-event history, goal/target producers, rallies, actual orders, complete observer analysis, source turn cadence or controller activation. Those remaining implementation/whole-game/huge-map gates stay unchecked. No independent retail verification is claimed.
