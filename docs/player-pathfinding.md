# Player-controlled route geometry correction

## SERVER-PATH-001 — skew-map preference used on a different grid

Released `robot/pathing/astar.cpp::DecayOrtho`177–195 discounts selected
skew-coordinate directions by5%. The Go port copied that test onto an
eight-neighbor square-coordinate world. The client's actual
`runtime/view/wrapped.rs::project_delta` maps `(x,y)` to screen displacement
`((x-y)*TILE_STEP_X, (x+y)*TILE_STEP_Y)`. The copied rule therefore favored
specific coordinate signs/axes, not straight player movement.

For displacement `(-3,0)`, the direct three equal-terrain steps cost300,
while the wandering `(-1,+1),(-1,-1),(-1,0)` route cost295. Merely rotating
the discounted axes is insufficient: discounted diagonal excursions could
still become cheaper than the direct path. This is a **Go geometry-port bug**,
not a newly counted defect in original CTP2's own coordinate system.

## Correction

Primary A* costs are now orientation-neutral for both controllers. Existing
terrain capping, air routing costs, affordable movement, fuel, domains, city/
stack/occupancy/ZOC and visibility checks remain separate and unchanged.

Human route shape is a strictly secondary equal-primary-cost tie: minimize
accumulated coordinate-axis steps (one for an adjacent cardinal step, two for
a diagonal). A direct cardinal journey cannot lose to opposing diagonal
excursions on equal terrain. All signs/axes and normalized wrapped deltas
are symmetric. This is not a pixel-distance estimate or a new movement cost;
a genuinely cheaper legal terrain detour still wins. Stable cost/ID ties
remain after that human-only preference. AI uses zero secondary preference,
preserving its existing primary costs and deterministic ties.

Both authoritative retained destination search and viewer navigation use the
same cost/preference policy, while a separate scan/sort test oracle computes
the arithmetic independently. Previous seeded human paths intentionally
change where they relied on the faulty geometry; no assertions/scenarios were
removed. AI, legacy budget, wrap and source capability tests remain.

## Exact destination and movement prefix

The client uses `set-movement-order` with the actual clicked coordinates.
The server retains those exact coordinates, executes only the legal affordable
prefix, and continues toward the same destination after ordinary movement
refresh. It does not substitute another destination or grant extra movement.
Tests execute the real command in all8 directions with only2 of3 steps
available, require the exact direct2-step prefix and zero remaining movement,
restart canonical state, then require exact final arrival and identical replay.

Explicit `move-unit` paths retain ordinary whole-path atomic validation; a
rejected/unaffordable submitted path is not silently truncated or rerouted.
Occupied destinations still require the advertised combat gesture/action;
path styling does not grant attack, hidden terrain or fuel permissions.

## Verification

Literal cost and real player-command prefix REDs reproduced the problem.
All-direction visible/direct routing, seam crossing, cheaper-terrain priority,
actual retained command/restart/exact arrival regressions pass. Engine navigation
race1.924s; full visibility/HTTP races7.097s/1.079s before the final clean-tree
commit gate. Isolated baseline-only verification additionally executed all1070 engine tests
in11 bounded normal batches (no omitted names), full visibility/HTTP races
5.650s/1.083s, full service normal1.213s, navigation/replay race3.184s,
native fuel/movement/range race1.780s, vet and exact537-file freeze. The ordinary
single-command engine run timed out45s and was NOT counted as passing; bounded
batches used the same deadlines and retained every case. Details are in
`plans/checklists/player-pathfinding.md`. Broader AI parity remains unfinished;
this fix does not activate a native controller or claim original skew-map parity.
