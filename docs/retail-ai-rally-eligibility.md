# Prepared observed rally permission and expense guards

`retail.AssessRallyPermission` ports `CTPGoal::Ok_To_Rally`: the one-agent early false, water-goal early true, land-goal water-army allowance and same-continent land-army requirement. Unknown target/agent terrain and partial connectivity remain unavailable; independently agreeing branches can still decide. `AssessRallyCost` ports `Goal_Too_Expensive`'s STRICT >12 total attacking UNITS and current value > needed value*3. It does not count committed armies instead of units or divide by a missing/zero value. Native double products are checked for nonfinite overflow.

Needed value consumes the existing `GoalStrengthObservation`, preserving explicit Known/Estimated provenance from the actual needed-force producer. A >12-unit comparison depending on an estimated target-derived need remains estimated; the <=12-unit early false consumes no irrelevant estimate. This is not ordinary action/route/garrison permission.

`NewOwnedRallyPlanner` admits own resources once, snapshots owned current cell/geometry/movement/strength facts and prepares current OBSERVED geography once. Query `Assess` accepts historical reconciled commitment order and the actual goal tile ID. A current observed connecting path proves same continent; separate incomplete observed components cannot prove different canonical continents. No global continent IDs, hidden bridge/coast scan, foreign private stats or current-terrain claims from stale cells are available. Closed distinct observed islands can prove a negative; missing target terrain stays unknown. Outputs and MP pointers are independently owned and concurrent queries cannot mutate the prepared frame.

## Evidence

Missing-API REDs `/tmp/ctp-retail-ai-rally-eligibility-red.log`, `...-owned-rally-eligibility-red.log`; GREEN/review `...-rally-eligibility-green.log`, `...-owned-rally-eligibility-green.log`, `...-rally-eligibility-review.log`. Needed-strength confidence has a distinct API-contract RED (`...-rally-cost-knowledge-red.log`), not a claimed runtime failure.

Literal cases: singleton/no target, water target despite different own land, connected current land, unknown terrain independently same component, unknown bridge between partial components, known closed separated islands, missing goal tile,13 actual own troops in2 armies, count12 versus13/value300 versus301 for needed100, unknown need and overflowing triple. Prepared caller/rule/domain/position/MP mutation, caller output alias, cancellation and eight concurrent sparse-million-cell query workers are covered.

Prepared query benchmark (`...-rally-eligibility-bench.log`,100ms): public geometry4 cells727.6ns/op versus1,000,000 cells694.6ns/op, both304B/7allocs. Only four observed cells and two own actors are needed in the sparse large case. Preparation is separate; these are bounded component query measurements, **not** full-turn huge-map acceptance.

Full expensive-goal/completion scheduling gates, current garrison/transport/path/space handling, temporary source rally-list movement/reciprocal chronology (AI-041), whole goal/squad/scheduler/controller integration and complete-game/replay/huge-map acceptance remain unfinished. Neither this frame nor the existing actual grouping body activates the full retail controller. Independent executable verification remains deferred.
