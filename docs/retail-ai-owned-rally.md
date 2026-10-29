# Corrected observed rally predicates and actual grouping tasks

## Native policy and exclusions

`retail.AssessRallyCompletion` ports `CTPGoal::RallyComplete`: at most one unfilled army POSITION, and each live army needs min(3, all other live armies) adjacent armies. AI-040 excludes the source's outer-army/self-position lookup and signed8 counters. Sparse exact current-cell counts and at most eight deduplicated pinned-geometry neighbors replace quadratic roster scans; wrapped aliases/self cells cannot manufacture neighbors. Unknown geometry/fullness remains unavailable; observed estimates remain labelled and an independent exact failure does not inherit irrelevant estimate dependence.

`retail.SelectRallyPartner` ports `RallyTroops`'s historical list tie and same full/partial ARMY-size preference, even over a closer opposite category. Army size is not `CTPAgent::IsArmyPosFilled`'s cell count. The native reciprocal move condition `GetRounds<=1` uses actual current minimum MP and source100*sqrt(distance²); same position is0 rounds, zero/nonexistent MP is not a divide/cast/resource grant. Coordinates use the existing pinned rectangular/wrap geometry, not a silent native-skew migration.

`ObserveOwnedRally` prepares actual own reconciled commitments/current MP/geometry, keeping supplied order. It counts only authorized current top-level projection objects at wanted own positions; no global canonical unit census or foreign private stat/type lookup occurs. An observed count>=12 independently proves cell fullness. A smaller visible count is explicitly an ESTIMATED predicate, not an exact claim about undetected foreign occupants. Missing own geometry/space stays unknown. Duplicate visible facts cannot certify fake occupants.

## Actual ordinary Group_With execution

`BeginOwnedRallyGroup` records source `CTPAgent::Group_With` SECOND-army REVERSE member order into the first target army. `NextOwnedRallyGroupCommand` emits ordinary leave/join; a standalone Go unit representing a native one-unit army first uses ordinary create-army with a deterministic identity/task/frontier-bound proposed ID. No direct membership mutation, foreign resource, RNG call or movement/fuel grant occurs.

All original target/source refs, current co-location, capacity and allowed memberships are revalidated before a transfer. Unexpected regrouping/extra members/removed or loaded references fail instead of commandeering another task. Actual canonical membership—not issued events—determines progress and completion. Strict actor/pin/task/creation-bound work keeps reverse order immutable, owns bytes, rejects corrupt/foreign/postdated/rebound/resurrected state and clears only after actual completion/failure on the next ordinary action/pass. Controller work batching now validates original/final rally task work and disallows cross-task sharing of rally/transport/refuel physical agents/units.

## RED → GREEN → review evidence

Missing-API REDs `/tmp/ctp-retail-ai-rally-red.log`, `...-owned-rally-red.log`, `...-owned-rally-group-red.log`, `...-owned-rally-group-checkpoint-red.log`; GREEN/review `...-rally-green.log`, `...-owned-rally-green.log`, `...-owned-rally-group-green.log`, `...-rally-review.log`.

Genuine runtime REDs fixed duplicate current visible metadata certifying nonexistent cell occupants (`...-rally-duplicate-facts-red.log`) and rally grouping bypassing transport physical reservation exclusivity (`...-rally-task-overlap-red.log`). Source literals cover four full square-neighbor armies, one/two partial cells, unknown/estimated fullness, missing coordinates,130 nonadjacent armies without narrow wrap, degenerate wrapped neighbor deduplication, stable farther same-partiality partner, equal-distance history, current500 versus499 MP, zero-MP/same-position and cancellation/admission. Declared completion work is linear and bounded.

Real compiled projector noninterference changes hidden enemy health/fuel/movement/attack/capacity without changing own rally observations/decisions/work. Real compiled-rule ordinary execution tests BOTH existing and virtual standalone targets: four/five leave/create/join commands preserve native reversed transfer IDs; rejected mechanics commit no work; stale CAS cannot replay; canonical restart after EVERY command restores the immutable task; all movement/fuel remain unchanged during grouping; actual memberships complete and an ordinary final pass clears refs. RNG panics on any draw (`...-owned-rally-group-command.log`). These are actual ordinary authority/restart cases, not independent executable parity.

Complete `Ok_To_Rally` continent/target permission, expensive-goal gate, full temporary-list rally-pass movement/reciprocal chronology, scheduler/goal/squad reconciliation/activation and complete-game/replay/huge-map acceptance remain unfinished. The live heuristic is unchanged; neither these predicates nor grouping alone complete full rally/Match_Resources(true).
