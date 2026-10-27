# Huge-map turn latency: AI scaling and parity-safe fixes

Investigation of server `d05750d`; **no gameplay/runtime changes**. Checklist: [investigation](../plans/checklists/huge-map-turn-latency-investigation.md).

## Conclusion

There is a reproducible, severe AI planning bottleneck, independent of SQL, network latency and the client. Exploration runs a fresh path search for every currently visible destination, for every movable owned unit. Each search rebuilds and sorts map-wide routing data, even when almost every destination is unreachable with the unit's remaining movement. One synthetic 9,800-visible-cell/one-unit planning call took **55.8 seconds**, allocating **48.7 GB cumulatively**, not concurrently.

This does **not** mean every huge-map turn takes 55.8 seconds: current visibility, remembered terrain, unit counts and candidate types matter. It demonstrates an algorithm capable of explaining extremely slow turns without invoking expensive strategic intelligence. Profiling the actual slow saved game is still necessary to establish its exact breakdown.

The prior [instant-turn optimization](instant-turns.md) is already implemented. Its measured maps had 384 cells. Current `internal/world/retail_settings.go:retailMapProfile` gives retail huge **70 × 140 = 9,800 cells**. Full-map work is now about 25.5 times larger; quadratic work can grow roughly 651 times before other factors. The old 384-cell results were explicitly not large-map acceptance.

## Measurements

Offline synthetic diagnostic against the current, unmodified packages; Go 1.23.0/linux-amd64, Ryzen 7 7840HS environment, `GOMAXPROCS=4`. No live HTTP, database access, credentials or game mutations. These are **individual wall-clock samples**, not production medians or end-to-end round timings; background load and GC affect them.

### AI candidate planning

A bounded rectangular all-plains projection, one owned land unit, movement/max movement 100, fresh first move, entry cost 100, corrected retail movement version 1. No cities, enemies, diplomacy, history or wrapping. All cells in the first table are currently visible with accessible land planning metadata. The unit starts at x=0, y=height/2. `ai.Plan` includes projection JSON decoding and all shared candidate generation, not command submission; production's typed driver uses the same `planProjection` path without that decoding.

| Visible cells | Planning time | Cumulative allocation |
| ---: | ---: | ---: |
| 384 | 74.7 ms | 75.1 MB |
| 1,024 | 548.5 ms | 566.9 MB |
| 2,500 | 3,941.6 ms | 3,186.8 MB |
| 9,800 | **55,832.9 ms** | **48,720.5 MB** |

Each call returned four candidates, not thousands of useful actions. The expensive work occurs before ranking/selecting the action. Four movable units on the 2,500-cell fixture took **17,989 ms** and allocated **12,741 MB**. No direct multi-AI full-turn timing is inferred from these figures.

With 9,800 **known** cells but only a contiguous square currently visible, leaving the remainder stale and without planning metadata:

| Currently visible | Planning time, one unit | Cumulative allocation |
| ---: | ---: | ---: |
| 25 | 34.7 ms | 36.3 MB |
| 100 | 91.1 ms | 75.0 MB |
| 400 | 322.1 ms | 280.2 MB |
| 1,600 | **2,287.7 ms** | **1,907.5 MB** |

These represent extensive remembered exploration, **not** an early game where the viewer knows only 25 cells. They also show why both visible and remembered counts belong in telemetry.

A separate profiled 2,500-cell/one-unit repetition took 3,387.5 ms. Of sampled CPU, approximately **72.7% cumulative** was under `explorationCandidates → PlanForAI → planMovement`, **29.1% cumulative** under `sort.Slice`, **13.2% cumulative** under `projectedStepAffordable`, and **17.8% cumulative** under background GC workers. These overlap; do not add them. This is a diagnostic workload profile, not percentages of a live server's whole turn.

### Other isolated costs

| Work | 384 cells | 2,500 cells | 9,800 cells |
| --- | ---: | ---: | ---: |
| One player's `MovementSight`, 20 nearby units | 0.58 ms | 4.09 ms | 15.09 ms |
| Inspect every tile once, no runtime pin/overlays | 1.14 ms | 36.60 ms | **589.05 ms** |
| One unsuccessful AI route to a distant target | 0.20 ms | 1.38 ms | 6.08 ms |

The sight sources overlap and reveal only 104 cells. The inspection test is a direct `Inspector.Tile` sweep, **not a full `visibility.Update` benchmark**. It demonstrates expensive linear lookups inside tile inspection even without production rules/overlays. Small-millisecond unsuccessful routing becomes seconds when repeated thousands of times.

## Findings and proposed fixes

### P1: Stop rebuilding the navigation world per destination

Locations:

- `internal/gameplay/ai/ai.go:explorationCandidates`, `embassyCandidates`, `visibleFrontier`, `firstHopImproves`, `selectRoute`.
- `internal/gameplay/visibility/visibility.go:planMovement`.
- `internal/gameplay/visibility/movement.go:projectedCanEnter`, `projectedStepAffordable`.

`explorationCandidates` calls `PlanForAI` for every non-stale destination and every owned unit with movement. Before any search can fail, `planMovement` scans units, creates an occupancy map, creates a tile map with capacity equal to **all known tiles**, filters it, builds an ordered slice, sorts it and builds a coordinate index. With K known cells, V visible cells and U movable owned units, even setup repeatedly incurs approximately U×V×K scanning/capacity work plus U×V×V log V sorting when all V cells are navigable. This is additional to graph search.

The neighbor index from the earlier optimization helps each expansion but is still rebuilt for each target. `projectedStepAffordable` replays the path for each successor and linearly searches the entire projection for each path tile. `projectedCanEnter` repeatedly scans units, definitions and cities. `visibleFrontier` rebuilds a coordinate visibility map per successful route. These create CPU and GC pressure rather than better decisions.

**Lowest-risk first fix:** introduce a request-scoped prepared navigation context built once per immutable viewer projection, with per-mover/army derived data:

- Stable ordered tiles, ID/coordinate indexes and currently visible membership.
- Occupancy, stack counts, cities, army members and unit-definition lookups.
- Terrain/domain eligibility, costs, accessibility and frontier flags.
- Reused per-search scratch buffers, with ownership and concurrent-call isolation.

Run the **same target-specific A*** over that context initially. Preserve exact costs, neighbor order, path tie-breaking, legacy/corrected pins, first-move exceptions, each army member's allowance, occupancy, stack limits, transport, terrain access and ZOC behavior. Avoid retaining mutable projection pointers in a process-global cache.

**Then avoid searches that provably cannot succeed:** compute a conservative reachable-target superset once per mover, including terminal enemy-ZOC tiles, and call the original target-specific A* only on that set. The superset must not discard any destination the existing planner can reach. Preserve candidate order/ranking and history semantics. Do not use arbitrary radius caps, top-N truncation or guessed tile movement costs.

**Potential larger optimization:** one movement-budget reachability search per mover instead of one search per target. This is not automatically exact: the current heuristic is target-dependent, ZOC may be entered only as a destination, and equal-cost alternatives can select different first hops/path lengths. Use the existing planner as an oracle and retain target-specific fallback where exact reconstruction is not proven. Cost equality alone is not sufficient.

### P2: Avoid low-ranked work when the winner is already certain

`planProjection` eagerly builds every family before sorting. Even when research, founding or another action will outrank every exploration action, the complete exploration cost is paid.

A driver-specific lazy selection path could skip a candidate family only when a proven score bound means it cannot beat the existing best under the **full** `Compare` tuple. Preserve public `Plan`'s complete candidate list if it is part of the supported/tested interface, and preserve the closeout candidate and action budget. Keep one source of truth for family scores/bounds and prove the driver selects exactly `fullPlan[0]`; do not merely add an early return after finding a plausible action.

This complements navigation improvements and helps early turns with higher-priority policy/production actions. Its impact on a real saved game is unmeasured.

### P2: Index visibility and tile inspection; stop calculating other viewers' sight

Locations:

- `engine/movement_route.go:MovementSight` scans the whole world for each owned sight source.
- `engine/combat.go:combatHasLOS`, `tileAtXY` use repeated linear tile lookup along sight lines.
- `visibility/visibility.go:Project` computes `visibleTiles(state)` for **every player**, then selects one player's result.
- `visibility.Update` repeatedly uses linear `tileByID`, `EffectiveTerrain` and `Inspector.Tile` for visible observations.
- `engine/inspection.go:Tile`, `MovementCost`, plus terrain/yield helpers, repeatedly scan tiles/overlays/cities. Inspector has a coordinate index but not a general ID/overlay/effective-terrain index.
- `planningTiles` loops enemy ZOC units over visible planning cells and performs linear tile lookups within that loop.

**Fixes:**

1. Compute only the requested player's sight for a projection.
2. Build immutable ID/coordinate/overlay/city indexes once per state/viewer operation; share the canonical-side inspector where safe. Memoize tile display facts at the appropriate state boundary.
3. Enumerate radius-local coordinates for sight and adjacent coordinates for ZOC rather than scanning the world. Preserve the exact current distance/LOS predicate, bounded/wrapped geometry, coordinate ordering and legacy duplicate-coordinate lookup behavior.
4. For an unchanged state, reuse sight and tile inspection within a request; longer-term, maintain invalidatable per-source sight/reference counts as retail did.

Do **not** drop the pre-command fog observation pass. It preserves what players saw before movement/destruction and upgrades incomplete legacy memory safely. Pre- and post-command state require distinct derived data. Never turn hidden live terrain into a refreshed remembered tile. Invalidate on movement, units/cities appearing/disappearing, terrain/overlay completion, ownership, vision effects and global radar changes.

### P3: Reduce command/projection/persistence amplification

`service.executeControllerCommand` performs pre-fog update → engine transition → post-fog update → full actor projection → canonical serialization → durable receipt/persistence for every action and closeout. AI separately reads/projects the pre-action state. Negotiated SSE then projects state for each subscribed viewer after wakeups. AI commands remain serial within a game, so per-command overhead accumulates across opponents.

These are confirmed call paths, **not a measured SQL breakdown for the user's game**. Follow the planner fix with stage measurements before choosing storage changes:

- Reuse request-scoped verified rules, indexes and derived calculations instead of removing authoritative validation.
- Bound/coalesce redundant same-revision viewer projection work by viewer and exact state identity; retain monotonic cursor/revision semantics and immutable ownership.
- Inspect full JSON aggregate/receipt sizes, load/update/commit timings, WAL/TOAST and allocations. The decoded-state cache has an **8 MiB total raw-input budget** and bypasses caching for a single larger state (`engine/decode_cache.go`), so large fog histories may lose its benefit. This threshold risk was not measured on an actual saved game.
- Consider a versioned, negotiated static-rules/delta protocol or storage separation only if projection/serialization dominates after CPU fixes. Do not silently shrink existing full-state receipts or remove durable replay/outbox/revision guarantees.
- AI exploration history is reread in full. A restart-safe distinct visited-destination view could reduce transfer while preserving current set membership; do not arbitrarily truncate history and change exploration behavior.

### P3: Other late-game/occasional paths to profile

- `engine/cities.go:terrainPathCost`: Dijkstra-like search scans tentative distances and **all world tiles** for each expansion, then calls terrain-cost helpers with further lookups. `empireDistanceHappinessPenalty → empireDistanceCost` calls it for non-capital cities when empire-distance scaling and runtime movement are configured; this can affect round recalculation, not just AI planning. Use an indexed adjacency graph and priority queue, preserving exact returned costs, start-cell cost and unreachable fallback; reuse capital-source distance results only while terrain/cost state is unchanged. This was source-reviewed, not timed here.
- `engine/barbarians.go:advanceBarbarians`: up to 400 multiplayer attempts or 4,000 single-human random-walk steps; repeated current-visibility/terrain checks can add spikes. Index/memoize the **same** predicates for this unchanged search state. `combatCurrentlyVisible` is not identical to `MovementSight` (for example transport/overlay handling), so do not substitute one visibility policy for another. Preserve RNG draw count/order, neighbor ordering and spawn selection; do not lower search limits as a performance shortcut.
- `visibility` legal-action generation has unit×unit, unit×tile and city×tile loops, often for adjacent interactions. Reuse the viewer indexes/local neighborhoods, keeping sorted output and stale/hidden-state restrictions identical.
- `AIWorker.RunOnce` is serial across games as well as within each game. A long planning call delays other games; the 32-drive budget is not a CPU-time budget and planning has no inner context cancellation checks. After removing algorithmic waste, consider bounded workers **across games only**, retaining per-game exclusion and transactional expected revisions. Cancellation should abort/discard planning, not submit a partial candidate set. Concurrency alone does not fix the 49-GB allocation workload.

## Comparison with released CTP2

Authoritative local source prefix: `ctp2/ctp2_source_code/ctp2_code/`.

- `ai/ctpai.cpp:CtpAi::AddExploreTargets` uses `explore_res = 5`, creates goal targets on a coarse grid and avoids creating another batch when the scheduler already has such goals. The server's per-unit/per-visible-destination candidate enumeration is **not** a literal copy of this retail architecture.
- `ai/strategy/agents/ctpagent.cpp:CTPAgent::FindPath` and `robot/pathing/robotastar2.cpp:RobotAstar2::FindPath` route armies toward selected targets; robot paths disable human `pretty_path` preferences.
- `robot/pathing/astar.cpp:Astar::FindPath` uses direct world-cell/neighbor access, per-cell search stamps, reusable A* allocation and a priority queue (`Astar.h` declares `DAPriorityQueue<AstarPoint>`). The server projected planner instead constructs fresh map graphs and repeatedly sorts its open slice. A heap with the **same `(estimate, spent, tile ID)` ordering** and predecessor/scratch reuse is another parity-preserving optimization, but profiling shows repeated world setup must be addressed first.
- `gs/gameobj/Vision.cpp` maintains a coordinate-indexed visibility/reference-count array; `AddVisible`/`RemoveVisible` modify radius-local cells, and `IsVisible` is an indexed lookup. Reconstructing every player's sight and repeatedly searching tile slices is server overhead, not required retail gameplay.
- Retail's `EndTurnButton` → director → `NewTurnCount::StartNextPlayer` → `Player::EndTurn` preserves ordered authoritative AI/upkeep progression. Preserve that progression and RNG/economy/combat semantics; optimize the redundant data work around it.

Thus the observation that retail was faster is consistent with algorithm/data-layout differences, not evidence that the server must skip original mechanics. Copying retail's coarse target sampler outright would change this server planner's decisions; treat a wholesale goal-scheduler/retail-AI port as separate parity work, not a supposedly transparent optimization.

## Recommended implementation order and acceptance

1. **Measure and prepare navigation once.** Add bounded private planner telemetry, regression/oracle fixtures and a prepared viewer/mover context. Eliminate per-target map reconstruction/sorting and repeated frontier/path tile lookups.
2. **Prune only impossible routes / dominated work.** Exact conservative reachability plus target-specific fallback; optionally lazy driver winner selection with proven family bounds.
3. **Index sight/inspection/projection.** Requested-viewer sight first, then local-radius enumeration and immutable lookup reuse. Preserve both fog observation boundaries.
4. **Profile the remaining whole round.** Prioritize empire-distance/barbarian, JSON/storage, SSE or inter-game scheduling only according to measured remaining cost.

Each implementation must use **RED → GREEN → REFACTOR**. Require exact candidate tuples/payloads or driver submissions as appropriate, visibility projection/fog bytes, final gameplay/event hashes, RNG states/draw order, receipt replay, action budget/closeout and command sequencing. Cover equal-cost routes, stale/hidden tiles, enemy ZOC, wrapped seams, legacy pins, roads/rail, first-move exceptions, mixed armies, stacks, transported units, global radar, terrain/overlay changes and restarts. Use fake stores, injected clocks and in-memory states, never live-game turn submissions as tests.

Performance coverage should vary independently: total world cells, known cells, visible cells, movable units/army sizes, opponents, cities/overlays, history, cold/warm caches and subscribers. Include retail huge dimensions, not only the historical 384-cell fixture. Track allocations as well as time. For the real slow save, time queue wait → projection → AI planning → each authoritative command stage → AI-chain completion → SSE delivery; normal command timings do **not** include the preceding AI planner CPU interval. Do not claim a universal sub-100-ms huge-map round from a microbenchmark.

## Verification and reproducibility

Existing relevant suites passed:

```sh
go test ./internal/gameplay/ai ./internal/gameplay/visibility ./internal/gameplay/service -count=1
```

Temporary diagnostic source: `/tmp/ctp-huge-map-diagnostic.go`; build overlay: `/tmp/ctp-huge-map-overlay.json`; binary: `/tmp/ctp-huge-map-diagnostic`; CPU profile: `/tmp/ctp-huge-map-plan.pprof`. The overlay replaces only the diagnostic build's logical `main.go`, not repository files or a running server. Example invocations:

```sh
go build -overlay /tmp/ctp-huge-map-overlay.json -o /tmp/ctp-huge-map-diagnostic ./main.go
GOMAXPROCS=4 /tmp/ctp-huge-map-diagnostic plan 70 140 1
GOMAXPROCS=4 /tmp/ctp-huge-map-diagnostic plan-visible-40 70 140 1
GOMAXPROCS=4 /tmp/ctp-huge-map-diagnostic sight 70 140 20
GOMAXPROCS=4 /tmp/ctp-huge-map-diagnostic inspect 70 140 1
GOMAXPROCS=4 /tmp/ctp-huge-map-diagnostic plan 50 50 1 /tmp/ctp-huge-map-plan.pprof
go tool pprof -top -cum /tmp/ctp-huge-map-diagnostic /tmp/ctp-huge-map-plan.pprof
```

Temporary diagnostics are not a committed benchmark suite or implementation. No live-save profile, remote hardware measurement, SQL/lock analysis, client profiling, actual huge-map full-round timing or optimized-result/speedup measurement was performed. Only this report and its checklist change the repository.
