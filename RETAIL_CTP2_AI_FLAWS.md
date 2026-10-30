# Retail CTP2 AI: safety and no-cheating deviations

Reference prefix: `ctp2/ctp2_source_code/ctp2_code/`. This is an audit log, **not a claim that the full retail AI has been ported**. The current server still uses its existing heuristic decision policy. Status distinguishes enforced boundaries from mitigations required when the affected subsystem is ported.

## AI-001 — Omniscient global map analysis

**Source:** `ai/mapanalysis/mapanalysis.cpp:MapAnalysis::BeginTurn`, especially the loop over every player's `m_all_units`, `m_all_armies` and `m_all_cities` (approximately lines 200–420).

**Evidence:** The routine collects army positions/attack strengths, special/nuclear/biological/nano counts, city values, trade and gross production for all players without an acting-viewer's visibility/detection gate. Global threat/value grids can therefore incorporate undiscovered opponents and hidden changes.

**Chosen mitigation:** Build each controller's analysis only from its authorized viewer projection, explicit historical observations and legitimately disclosed diplomatic intelligence. Unknown facts stay unknown; last-seen information must not update from live hidden objects. No canonical world pointer, global foreign army enumeration or hidden-terrain heuristic inside AI. Changing only an unobserved enemy must not affect the controller's inputs, chosen commands or RNG consumption.

**Status:** The existing projection-only driver boundary is enforced by privacy tests. An explicit-observation threat/value/own-rank/conventional-risk core is now implemented, with contact-gated sums/extrema, unknown values/metrics and estimated strength explicit. Source `GetProductionRank/GetGrowthRank/GetCommerceRank(all_players=false)` fall back to global all-player extrema on equal own ranges; the pure observer core now returns zero for those equal ranks without consulting foreign extrema. Complete authorized observation producers, all analysis families, their end-to-end noninterference suite and policy activation remain **unimplemented**.

## AI-002 — Aircraft-carrier lookup does not assign its output distance

**Source:** `ai/ctpai.cpp:CtpAi::GetNearestAircraftCarrier` and `GetNearestRefuel` (approximately lines 2321–2423).

**Evidence:** `GetNearestAircraftCarrier` accepts `double &distance`, tracks `squared_distance` and can return true, but never assigns `distance`. Its caller applies `sqrt(distance)` after success. If the preceding nearest-city search did not initialize that variable, this reads indeterminate memory; otherwise it uses a distance unrelated to the chosen carrier. The transport suitability test also asks whether `tmp_army` fits inside its own transport data rather than checking the aircraft army. When GetNearestRefuel is queried at a goal/other start position, carrier lookup still measures from the aircraft's current position, so it can choose the wrong refuel return destination.

**Chosen mitigation:** Return a typed optional refuel candidate containing the chosen location and initialized squared distance. Check the requesting aircraft against the candidate transport; validate candidate existence, ownership/capacity/domain and usable fuel range. Use the actual query origin, checked distance arithmetic and stable ties. No candidate means no refuel move, not an assertion or an uninitialized destination. Test no city, no carrier, wrong cargo classes, multiple carriers and exact fuel boundaries.

**Status:** An owned observer-only refuel planner now implements initialized query-origin distance, actual-requester source first-fit compatibility/free capacity, native city/carrier/airfield phases, explicit unknown/none and caller-owned typed outputs. Real current own resource/facility data feed native bid return distance without negative absence discounts. It excludes self/foreign/space carrier candidates and never reads hidden geography. Owned immutable refuel missions now join full-route actual fuel guards, affordable ordinary movement prefixes and exact ordinary carrier loading, with command/work CAS, multi-round canonical restart, arrival/membership completion and ordinary physical refill/terminal-pass cleanup tests. Complete opportunity-loop bombard/phase chronology, exclusive scheduler/goal-change integration and activated whole controller remain unfinished; this is not a completed live refuel controller.

## AI-003 — Empty/unusable research list can select an invalid advance

**Source:** `ai/ctpai.cpp:CtpAi::SetResearch` (approximately lines 2588–2667).

**Evidence:** `advance_index` starts at -1. The final check is only `advance_index < g_theAdvanceDB->NumRecords()`, so an empty list permits `SetResearching(-1)`. A nonempty list with no researchable item can retain the last unavailable item. Assertions are not sufficient production validation.

**Chosen mitigation:** Represent selection as an optional valid/researchable advance, preserve ordered retail list and agreement/personality logic, and revalidate through the normal command gateway. Do not submit a negative, nonexistent, already-owned or otherwise unavailable advance. Document source-supported exhausted-research tax behavior separately rather than inferring it from invalid indexing. Tests must cover empty list, unavailable final record, stop-research agreements and exhausted tree.

**Status:** Current heuristic research selection already uses projected available advances. The separate Go governor selector now implements ordered retail researchability/agreement/trust-duration decisions and returns explicit absence for empty, unavailable or entirely agreement-blocked lists. It does not activate the full research/personality controller or invent a zero-science-tax exhaustion command.

## AI-004 — Trade-risk analysis divides by empty path length

**Source:** `ai/mapanalysis/mapanalysis.cpp:MapAnalysis::BeginTurn`, trade-source loop (approximately lines 365–380).

**Evidence:** Computes `(double) route_value / path->Num()` and converts to integer without checking an empty path. An empty route can generate a non-finite value and invalid integer conversion; null path data also must not be dereferenced.

**Chosen mitigation:** Validate an optional route path before analysis, skip invalid/empty paths for per-cell attribution, preserve valid-route integer rounding, and emit a bounded private diagnostic without hidden path contents. The controller must not repair or mutate authoritative routes. Test empty/missing/stale paths and positive valid paths.

**Status:** The observer trade-risk core now handles missing/empty paths as explicitly unknown/unusable per-cell risk, retains source floating/truncation order for valid paths and never mutates/repairs authoritative routes. The viewer-route producer rejects stale endpoints and does not invent the path omitted by the current DTO. Scoped knowledge flags/finite admission provide bounded private diagnostics without path contents. Complete authorized path production, trade planning and live integration remain unfinished.

## AI-005 — Unchecked goal-limit narrowing

**Source:** `ai/strategy/scheduler/scheduler.cpp:Scheduler::GetMaxEvalExec` (approximately lines 2150–2174).

**Evidence:** Multiplies double evaluation/execution rates by city count when the corresponding per-city flag is set, floors the results, then casts directly to `sint16`. Non-finite or out-of-range values do not have a safe portable conversion. Negative values **within** the signed range are representable and naturally suppress matching; they are not an overflow bug.

**Chosen mitigation:** Preserve double multiplication, all flag OR combinations, floor and signed in-range results. Return an explicit error for impossible negative city counts, non-finite values or results outside -32768…32767. Do not wrap, silently cap or replace the source's signed behavior with a new heuristic.

**Status:** Implemented in `OriginalAIGoalElement.Limits`, with 384 literal Go source fixtures and additional signed/range boundaries. These are source-justified arithmetic tests, not an independent retail-game execution oracle. The full scheduler is still unported.

## AI-006 — Mismatched array deallocation during strategy merge

**Source:** `gs/newdb/StrategyRecord.cpp:StrategyRecord::Merge`, government-array resize branch (approximately lines 2659–2671).

**Evidence:** The array is allocated with `new sint32[...]` but the resize path uses scalar `delete m_Government`. This mismatched deallocation is undefined behavior; it is not a decision-making rule to reproduce.

**Chosen mitigation:** Use owned Go slices for versioned strategy state and retain the source's ordered partial-update semantics without manual deallocation or shared mutable parent arrays. Add merge/restart/ownership tests before implementing composition; simply replacing every array with the incoming array would not preserve the source's behavior.

**Status:** Static composition is implemented in `rules.OriginalAIProgram`, using owned Go trees/slices and exact prefix/keyed/optional-presence behavior, with source-backed merge/reconstruction/concurrency tests. Persistent active-strategy selection and the running retail controller remain unimplemented. See [composition evidence](docs/retail-ai-composition.md).

## AI-007 — Invalid plan can prevent scheduler iteration from advancing

**Source:** `ai/strategy/scheduler/scheduler.cpp:Scheduler::Sort_Matches`, approximately lines 550–580; `Plan::Plan_Is_Needed_And_Valid` rejects missing goal/squad or an empty squad.

**Evidence:** The invalid-plan branch asserts and then `continue`s without incrementing or erasing the current iterator. With assertions disabled, a stale plan can loop forever.

**Chosen mitigation:** Validate identifiers, references and complete historical agent order before allocation. Remove pruned/incompatible/dead/empty references through bounded reconciliation rather than revisiting an invalid entry indefinitely. A malformed graph returns an error, not a successful turn completion.

**Status:** Implemented for the Go allocation-phase kernel, with malformed-link/duplicate/history/cancellation tests. Full execution lifecycle and persistent scheduler reconciliation remain unported.

## AI-008 — Scoring, plan averaging and zero-speed conversions are unsafe

**Source:** `ai/strategy/goals/ctpgoal.cpp:Compute_Raw_Priority/Compute_Matching_Value`; `ai/strategy/scheduler/Plan.cpp:Compute_Matching_Value`; `squads/squad_Strength.cpp` count arithmetic.

**Evidence:** Priority converts to signed utility before clamping. ETA divides by minimum movement without checking zero; converting non-finite/out-of-range terms is unsafe. Plan averaging accumulates signed-32-bit utilities and a signed-16-bit army count before division, so many valid positive bids can overflow. Narrow strength counts also wrap in extreme cases.

**Chosen mitigation:** Preserve valid-range source arithmetic, float32 intermediate distinctions, signed truncation and exact boundary behavior. Use wide checked count/sum intermediates. A stationary army cannot bid for a nonlocal destination; a zero-distance task has zero ETA even with zero movement. Non-finite/out-of-range score terms produce explicit errors rather than undefined conversions. Preserve signed source value sums rather than inventing a nonnegative shield-cost constraint.

**Status:** Implemented in the pure Go arithmetic/allocation core with literal precision/truncation/bounds/overflow and zero-speed gate cases. This does not certify or activate a full goal producer or controller.

## AI-009 — Goal tie ordering is not a portable pointer identity

**Source:** `Scheduler::Prioritize_Goals` sorts `Sorted_Goal_ptr` pairs with `std::greater`. `scheduler_types.h` also declares a global priority-only `operator<` for the pair. Its interaction with the standard pair/greater operators depends on the old compiler/library lookup behavior; it is not justified to assert that every retail build used pointer ties. Plan and agent list sorts are stable by matching value.

**Chosen mitigation:** Make equal-priority order explicit: recorded creation sequence (oldest first), then stable goal ID if sequences coincide. Preserve historical plan/agent order for equal matching values and goal database ordinal for cross-type undercommit ties. This matches priority-only stable-list intent and deliberately avoids pointer-dependent behavior on implementations selecting the standard pair comparator. Exact original-binary tie behavior still requires an independent trace; the source header alone is not proof.

**Status:** Allocation ordering and actor/pin-bound map-goal creation sequences are implemented/tested. Versioned pending/live queues preserve native per-type order and settlement-only duplicate merge, consume IDs without reuse, survive canonical checkpoints and ordinary-command work CAS/restart, and reject rewinds/rebinding/resurrected IDs. The running controller has not switched; complete event/target lifecycle, whole-controller memory/actions and activation remain unfinished.

## AI-010 — Packed vision references and overflowing legacy ranges

**Source:** `gs/gameobj/Vision.h` reserves the high bit of a uint16 cell for exploration; `Vision::DoFillCircleOp` increments/decrements the packed value without overflow/underflow checks. The previous server scanner also used unchecked signed coordinate subtraction/absolute-value/range addition before LOS.

**Evidence:** Extreme overlap can wrap retail's 15-bit visible count and corrupt current/explored state. Unrepresentable server coordinate differences can look near after overflow and initiate an effectively unbounded LOS walk.

**Chosen mitigation:** Maintain current visibility in wide per-cell reference counts, separately from canonical durable explored/last-seen state. Aggregate identical source footprints with multiplicity; remove only actual old contributions. Reject unrepresentable displacements, use checked coordinate operations, and bound candidate enumeration by local footprint or actual cell count for large radii. Preserve ordinary existing pinned range/LOS and stealth/detection gates rather than silently adopting native skew geometry.

**Status:** Implemented in authoritative `engine.MovementSight`, with 40,000-overlap, removal/rebuild, tiny-wrap, extreme-range, cache/revision/concurrency and privacy regressions. See [maintained visibility evidence](docs/retail-ai-maintained-visibility.md). This is not a full retail controller or native-coordinate engine migration.

## AI-011 — Transport recruitment loses earlier success and misplaces sorted-tail insertions

**Source:** `ai/strategy/scheduler/scheduler.cpp:Scheduler::Add_Transport_Matches_For_Goal`, approximately lines 2071–2149.

**Evidence:** `match_added` is reset for each transport squad, so the final squad can erase an earlier successful match and incorrectly fall through to GOAL_FAILED. The routine also retains the pre-sort tail-head iterator across splicing/sorting. That iterator remains valid but no longer necessarily points to the sorted tail's beginning; a new higher-valued transport can consequently be inserted behind a lower-valued existing one.

**Chosen mitigation:** Accumulate success across all transport squads (existing references still count, even with BAD current bids, as source specifies). Recompute existing transport bids, stable-sort only the unvisited suffix, then start new-match insertion at its actual beginning. Preserve source insertion-before-equals and never revisit the executed prefix. No usable/existing transport still follows failure rollback and demand accounting.

**Status:** Implemented in the resumable Go execution coordinator. Literal tests cover a good first/bad last squad, existing BAD references, old-tail-head movement, equal insertion, no transport and restart across dynamic insertion/removal. Task bodies/pathfinding and durable gateway integration remain unimplemented; this is not a claim that the running controller now executes the full retail transport policy.

## AI-012 — Governor missing-type/default paths access invalid or indeterminate state

**Source:** `ai/CityManagement/governor.cpp:ComputeDesiredUnits`, `ComputeBestMilitaryReadiness`, `GetMatchingSequence` and `GetGovernmentAdvice`.

**Evidence:** Settler demand indexes `m_currentUnitCount[best_unit_type]` before checking that best_unit_type is nonnegative. Freight demand divides by selected unit movement capacity before converting ceil to an integer. Missing ReadinessLevel leaves the returned local uninitialized. A later DEFAULT sequence element with Top/Bottom can consume stale/uninitialized rank after an earlier winner. Empty sequence fallback indexes elem_num-1. The advice routine also looks up the new government for both old/new comparisons and can access -1 when none is available.

**Chosen mitigation:** Represent unavailable types/sequences explicitly; a missing settler yields no demand and no array access. Reject selected nonpositive freight capacity rather than divide by zero. Require valid configured readiness and treat DEFAULT as fallback-only without reading prior metric state. Empty sequence means no choice, not an arbitrary record. Preserve normal list order, support carry, integer division/truncation, signed in-range demand and strict comparisons; checked wide arithmetic rejects invalid numeric overflow. Any future advice port must separately validate both government identities and compare the actual current record.

**Status:** Implemented in the pure governor selectors/demand/production-category algorithms, with literal source outcomes and absent/zero/overflow/default cases. Original active governor roles/lists/sequence binding now closes into those selectors, preserves optional presence and explicitly returns no choice for empty rules rather than record0. A real compiled owner-only eligible item bridges the native choice through normal empty-queue ordinary production and canonical restart; tracked accepted normal append receipts now drive shared typed desired-role decrements with actual two-city restart/CAS evidence. Positive observed deferred failure handling now leaves desired counts untouched and permits the next request without guessing from absence. Native owned-city list order now derives from exact append/stable-delete/recapture history at an explicit empty baseline, not sorted IDs; actual two-city founding/restart/pass preserves [Z,A] despite the sorted [A,Z] snapshot. Legacy/nonempty pre-activation order stays unknown; [city-list evidence](docs/retail-ai-native-city-order.md). A normal native city build coordinator now consumes that current saved order, snapshots the compiled active static closure, walks exact visits, waits for prior outcomes, skips busy/lost/guarded unavailable branches without debit and reexecutes current steps through ordinary work CAS. Actual source Z/Defense -> accepted receipt -> native A/Air tie -> second real queue/restart/pass proves ordered shared-demand body orchestration; [normal-pass evidence](docs/retail-ai-normal-city-build-pass.md). Complete dynamic production inputs, first-war/cross-invocation/retained missing-command chronology, sliders, population, road/public-works/trade/endgame execution, advice and full viewer/controller integration remain unimplemented. [Build-binding evidence](docs/retail-ai-governor-build-binding.md). No new units, gold or AI-only grants are created by these helpers.

## AI-013 — Slider rollback flags and assertion-only search bounds

**Source:** `ai/CityManagement/governor.h:SlidersSetting::operator=` self-assigns each optimization flag instead of copying the right-hand side; equality deliberately compares only deltas. Governor slider search loops rely on debug assertions and the negative-sum loop increments one point at a time.

**Chosen mitigation:** Use full Go value copies for last-success rollback while retaining delta-only change comparisons. Normalize checked expectation-relative ranges; use read-only own-city forecast evaluation and actual-setting memoization rather than probing authoritative player state. Batch equivalent production/gold/food negative-sum increments and detect repeated states, preserving valid source outcomes without billion-step malformed-input loops. Cancellation/forecast errors do not report successful optimization.

**Status:** Slider search algorithms and explicit evaluator boundary are implemented/tested, including source chronology, last-success restoration, extreme expectations and MinInt64 magnitude. Complete TestSliderSettings economics, authoritative forecasting and selected-command orchestration are not yet implemented. Source EatFood only updates derived consumption/delta fields; no claim is made that it repeatedly subtracts stored food during probing.

## AI-014 — Population food-worker division and build fallback are not safely bounded

**Source:** `ai/CityManagement/governor.cpp:ComputeMinimumFoodWorkers`, `ComputeNextBuildItem`, `AssignPopulation`.

**Evidence:** Empty city-size tables leave radius pointers/food locals uninitialized. Partial radius food can be zero before division and ceil-to-integer conversion; unachievable consumption can demand more workers than population. Final build fallback unconditionally reads the best defense type without checking unavailable type/city-full/buildability. In AssignPopulation, the temporary city's entertainers are first cleared, then adjusted by a delta measured from the original city; existing entertainers can consequently produce invalid temporary counts. Unchanged-benefit branches also leave original counts outside the new assigned-budget accounting.

**Chosen mitigation:** Explicit absent/infeasible food-worker outcomes with checked interpolation and real population limits. Revalidate defense fallback before suggesting production. Full specialist assignment must use absolute, owned forecast counts, account for every retained specialist and validate population conservation before ordinary commands; do not blindly replay invalid temporary-city deltas.

**Status:** Food-worker bounds, entertainer arithmetic, population-rule matching, bounded build-sequence dispatch/fallback and pure specialist assignment/benefit chronology are implemented/tested. Specialist forecasts now use absolute owned counts, cap/account retained counts, preserve slaves/minimum food workers and handle zero-discretionary mandatory entertainers or infeasible minima explicitly. Leftover nonproductive workers remain real citizens rather than invented specialists. Full economic forecast producers and authoritative command integration remain unimplemented; the live heuristic is not claimed fixed or replaced by these algorithms.

## AI-015 — Reversed deficit checks, zero-income division and stateful slider probes

**Source:** `ai/CityManagement/governor.cpp:TestSliderSettings/SetSliders`, `gs/newdb/strategy.cdb:DeficitSpending/MaximumWagePercent`, `gs/gameobj/CityData.cpp:ProcessFood/CollectOtherTrade`, `gs/gameobj/citydata.h:GetNetCityGold/GetGrossCityGold`.

**Evidence:** The schema defines DeficitSpending as the maximum fraction of savings spent per turn. The test instead rejects `surplus > -savings * fraction` (small deficits), only while `total_gold + surplus > 0`, so larger deficits and insolvent cases can bypass that rejection. Gross resource gold is not spendable net income after commerce modifiers/conversion/crime. Wages divided by zero gross income yields NaN/Inf-dependent admission. Each probe calls SetSliders(false) then modifies city derived food/trade/production/happiness fields without CollectResources to reset the basis; ProcessFood and CollectOtherTrade can consequently compound previously processed values. EatFood updates consumption/delta fields, not repeated subtraction from stored food.

**Chosen mitigation:** Evaluate each candidate from an independently owned, fresh own-city resource basis, without mutating real sliders, resources, happiness or RNG. Keep individual city food/happiness and empire production/readiness gates. Define zero income explicitly (zero wages passes; positive wages fails). Wage-ratio policy still uses gross gold, as source. Correct deficit/affordability using net income minus wages/building upkeep, reject negative projected treasury, and permit spending *up to* the configured savings fraction including equality. Use checked integer sums and reject inputs/totals beyond exact binary64 integer range before source-style float ratio/budget comparisons. This is an explicit safety deviation, not claimed retail-identical behavior for the defective cases.

**Status:** Pure economic assessment implemented/tested with individual-city gates, franchise/readiness equality, zero income, wage boundaries, negative trade, exact allowed deficit, excessive/unaffordable deficits, gross-versus-net differences and numeric/identity rejection. Complete fresh city forecast producers and live orchestration remain unimplemented; the live controller and full forecast path are not claimed fixed from assessment alone.

## AI-016 — Map-analysis grid bounds, wrong value extrema and risk return

**Source:** `ai/mapanalysis/mapgrid.h:Resize/Relax`; `mapanalysis.cpp:GetMaxAlliedValue/GetMaxEnemyValue/MostAtRiskCity/AtRiskCitiesValue`.

**Evidence:** Grid padding tests a nonzero quotient instead of a nonzero remainder; small dimensions versus resolution can leave zero-sized arrays, and the active relaxation unconditionally wraps both axes. Value extrema read threat grids instead of value grids. Happiness extrema are truncated to sint32 but the numerator uses double happiness, allowing normalized ranks above one. MostAtRiskCity returns the last iterated ratio, not the chosen city's ratio (and reads an uninitialized ratio with no cities). AtRiskCitiesValue can pass the all-opponents sentinel -1 to the nuclear-weapon array accessor. Several continent/population/territory summary accessors return sint16 and can wrap large-map counts.

**Chosen mitigation:** Explicit public geometry/positive resolution, checked ceil dimensions without phantom cells, pinned wrapping and bounded local relaxation storage. Keep source two-step integer/float32 attenuation and all-eight-neighbor order rather than inventing different influence weights. Correct value extrema to value grids, use actual double happiness extrema, retain the selected city's risk and use explicit missing/sentinel handling rather than negative indexing. Use only viewer-authorized facts; AI-001 continues to prohibit unseen censuses/global rank fallback. Current server rectangular geometry remains pinned, not silently changed to native skew MapPoint storage.

**Status:** The bounded immutable influence grid, pinned wrapping/ceil geometry, source two-stage arithmetic, owned scratch and zero-value/cancellation/overflow hardening are implemented/tested. The observer-input threat/value/own-rank/conventional-risk core now also fixes value extrema, fractional happiness normalization, selected-risk/empty/sentinel handling and hidden-global own-rank fallback. Full authorized snapshot producers, strategic-weapon accounting, continent/trade/settlement analysis and policy integration remain unfinished; no complete map analysis or live-policy fix is claimed.

## AI-017 — Road neighbor comparison squares a squared distance and truncates threat ranks

**Source:** `ai/CityManagement/governor.cpp:ComputeRoadPriorities`.

**Evidence:** neighbor_dist is GetSquaredDistance; min_dist is replaced with that squared distance then squared again in the next comparison, so a farther later city can displace the nearest. The normalized double threat rank is stored in sint32, discarding most nonzero priorities. The initial width*height and subsequent squaring can overflow.

**Chosen mitigation:** Compare checked squared distances in the same units, retain source first-tie order, preserve double threat ranks and explicit no-neighbor outcomes; road routing must use known geometry/terrain and ordinary public-works commands.

**Status:** Documented requirement; full road/public-works implementation remains unfinished.

## AI-018 — Cargo army strength uses carrier hitpoints and dereferences absent cargo

**Source:** `gs/gameobj/ArmyData.cpp:GetArmyStrength` cargo branch.

**Evidence:** Iterates cargo records but reads m_array[i].GetHP(), the carrier, for every cargo contribution. A damaged carrier therefore changes the modeled health of unrelated cargo. Foreign cargo/health are also not automatically viewer-authorized. The cargo branch also narrows own HP to sint16 rather than retaining the normal branch's wider HP. The same routine dereferences `GetCargoList()->Num()` without a nil check, while ordinary nontransport units initialize `m_cargo_list=NULL` (`UnitData` constructor and inline getter); the Go port must not recreate this crash path.

**Chosen mitigation:** Use each authorized contributing unit's own health, represent an ordinary no-cargo list as safely empty, keep hidden cargo absent, and label public-type estimates as estimates rather than hidden actual strength. Retain source category/transport semantics only where safe and supported by authorized facts.

**Status:** The viewer-DTO force producer now uses each authorized cargo unit's own HP, omits absent hidden cargo, labels foreign public-type strength estimates and never consumes foreign private live counters. Source loaded-carrier contribution semantics are otherwise retained. Checked products/public-type/position admission and cancellation are tested, including real-projector hidden-live-state noninterference. Source-owned army resources now have pinned public classification, base-record strength/cargo/count production and source scheduler grouping/order/reset bridges; per-instance combat-context counters are not substituted for Unit::GetAttack/GetDefense/record ranged/firepower/capacity. Own HP stays checked/wide and no-cargo lists safely empty. Complete opponent-sensitive combat modifiers, nested-transport support, full observer-frame/task integration and live activation remain unfinished.

## AI-019 — Piracy value depends on player clear order

**Source:** `ai/mapanalysis/mapanalysis.cpp:BeginTurn`, `AddPiracyIncome`; `mapanalysis.h:GetTradeAtRisk/GetPiracyLoss`.

**Evidence:** The per-player loop clears that player's value grid, then processing a victim's routes adds value to the pirate's grid. A pirate processed later subsequently clears that contribution, so identical piracy can produce different asset value by player ordinal. Route/income/cell accessors also narrow sint32 accounting to sint16. Unknown/empty paths must not be divided into per-cell amounts or filled from hidden geography (AI-004/001).

**Chosen mitigation:** Admit all observer-authorized route contributions before constructing any actor field, retain source scaled-per-cell floating truncation and no-relax trade/loss fields, use checked/wider accounting, and carry explicit unknown path/value/piracy states. Unknown intelligence is not zero real trade or a license to query hidden route paths.

**Status:** Observer trade-risk/loss/income/value-credit core and viewer-route observation producer are implemented/tested. Contributions precede field builds, source scaled path truncation and unrelaxed trade/loss fields are preserved, accounting is widened/checked, and unknown route/path/piracy states remain explicit. Runtime review REDs corrected known-no-piracy versus unknown amount and accidental consumption of a foreign route's private amount. Complete authorized path production, trade planning/commands and activation remain unfinished.

## AI-020 — Settlement empty/end iterators and wrong growth-update center

**Source:** `ai/mapanalysis/settlemap.cpp:HandleCityGrowth/GetSettleTargets`.

**Evidence:** GetSettleTargets dereferences begin() before checking for an empty list, skips counting the first candidate, and increments the current iterator before applying the new-continent bonus, potentially dereferencing end() and modifying the wrong target. HandleCityGrowth overwrites its center variable during the invalidation loop and reuses the final visited position as the distance-penalty center. KillCityEvent clears only the former city's center, leaving obsolete exclusion rings/penalties elsewhere. The nonwrapped upper-border test admits an endpoint whose radius can extend beyond the map; tiny wrapped radius scans can count the same physical cell repeatedly. The shared global cache also incorporates hidden foreign city growth unless replaced by observer-derived data (AI-001).

**Chosen mitigation:** Fresh observer-relative, owned settlement facts; preserve the actual city center; safely handle zero/one target, count and bonus the candidate actually retained, then enforce per-continent caps/spacing with stable deterministic ties and bounded checked geometry. Unknown/unobserved scores/terrain/continents must not be filled from canonical state.

**Status:** Safe source-ranked candidate selection handles zero/one target, actual-target first counting/bonuses, stable ties/caps and bounded exact spacing. Fresh observer radius scoring now keeps real city centers, recomputes known exclusion/penalty facts after observed removals, rejects incomplete off-map footprints and deduplicates physical tiny-wrap cells. The viewer producer supplies versioned public score/radius facts; unknown facts and last-seen provenance stay explicit. Pinned canonical owned-city event production now retains accepted intermediate create/capture/loss/population chronology without foreign private city reads. Bounded actor-only historical reads now provide fixed-frontier/actor-relative continuation with explicit gaps and pin checks, without foreign facts/ordinal census. Actor/pin-bound replay into settlement memory now preserves intermediate growth/capture/loss, rejects discontinuities, gates planning on drained snapshot reconciliation and prepares ordinary-command work checkpoints. Production baseline/retention/activation, complete authoritative site/task eligibility and whole-controller integration remain unfinished. No iterator/cache bug is claimed fixed in the still-active heuristic.

## AI-021 — Empire bounding rectangles mix axes and unsafe iteration bounds

**Source:** `ai/mapanalysis/boundingrect.cpp:Add/Get/GetCenter/Normalize`.

**Evidence:** Add compares an upper-left Y wrap flag with the incoming lower-right X flag. The row/column Get assigns Y from lowerRight.x. Indexed Get stops on max_columns rather than max_rows and divides by zero on zero-width rectangles; rectangular areas can therefore repeat or exceed their intended rows. Wrapped GetCenter writes the Y midpoint into center.x and leaves center.y unset. Normalize adds/subtracts an axis size only once, which is insufficient when expansion exceeds a small map dimension.

**Chosen mitigation:** Checked public geometry and explicit, owned axis intervals; independent X/Y operations, correct finite row-major enumeration, empty rectangle handling, full-axis/multi-wrap normalization and deterministic centers/unions. Empire history may use only this actor's authorized city/army events, never global foreign centers.

**Status:** Safe owned interval bounds, half-open row-major iteration, zero-size anchors, independent wrapped centers, saturating expansion, minimal circular unions, bounded cancellation-aware enumeration and versioned checkpoint reconstruction are implemented/tested. Equal union spans retain the history anchor explicitly. Actor/game/rules/catalog-bound settlement observation history now drives own city/initial-army bounds and ephemeral10-cell query expansion with strict restartable component memory. Pinned canonical owned-city event production now preserves intermediate accepted mutations, including same-command population loss/regrowth; bounded actor-only historical reads with explicit completeness are implemented. Actor-bound event replay now retains intermediate own city extents through shrink/loss and restart, with explicit baselines, drained-frontier planning gates and ordinary-command checkpoint preparation. Production activation plus full controller/task integration remain unfinished. No canonical foreign centers enter these components. No axis/undefined-center/indexing bug is retained.

## AI-022 — Protected early cities consume the modeled nuclear target slots

**Source:** `ai/mapanalysis/mapanalysis.cpp:AtRiskCitiesValue`, `gs/gameobj/CityData.cpp:SafeFromNukes`.

**Evidence:** The test is `cityOrdinal < opponentNukes && !city.SafeFromNukes()`. A protected early city still consumes one of those ordinal slots; an unprotected later city can then be modeled as safe from the same unused weapon. This contradicts the function's explicit assumption that the opponent uses all its weapons. The all-opponents -1 indexing hazard is separately AI-016; real foreign arsenals are not automatically authorized intelligence (AI-001).

**Chosen mitigation:** Allocate admitted observed nuclear threats to the first vulnerable cities in explicit source order, without consuming a weapon on a protected city; otherwise retain conventional city-risk/value arithmetic. Count completeness and own defense availability stay explicit. Aggregate only contacted hostile observation stockpiles; never index a sentinel or query a hidden actual arsenal.

**Status:** Observer strategic-risk arithmetic, explicit all-hostile aggregation, source-order vulnerable retargeting and count/defense/confidence admission are implemented/tested. The viewer producer counts only public unit types (including own cargo/space exactly once), labels foreign stockpiles incomplete and keeps unclassified types unknown. The ordinary owner-only city inspector/projection supplies effective protection without foreign building disclosure. Full observer-frame/diplomatic/task/controller integration remains unfinished; no live policy replacement is claimed.

## AI-023 — Strategic-state insertion, threat narrowing and missing-unit fractions

**Source:** `ai/diplomacy/diplomat.cpp:ConsiderStrategicState`, `ai/diplomacy/sstateevent.cpp:DefenseLevel_NextSStateEvent`, `ai/CityManagement/governor.cpp:PercentUnbuilt`; callback chronology is `gs/events/GameEventHook.cpp:AddCallback` plus `ctp/ctp2_utils/pointerlist.h:Walker::Insert`.

**Evidence:** State insertion decrements the first greater-priority iterator before insertion, so [150,800] plus200 becomes [200,150,800], allowing lower priorities to overwrite higher ones. At capacity a new smallest state is inserted in the wrong place and the discarded head need not be the smallest. DefenseLevel narrows the threat to sint16, making the >50000 branch unreachable and wrapping other strong threats negative. PercentUnbuilt performs signed integer division before returning double, so one missing unit out of two returns0 instead of0.5 and changes attack/buildup gates. Same-priority callbacks execute in reverse registration order because AddCallback inserts before equal priority; this safe chronology must not be mistaken for registration order.

**Chosen mitigation:** Stable ascending strategic priority with source actual callback tie order, retain at most the strongest10 states; evaluate defense on checked wide observed threat and use actual fractional demand for >=/<=0.5. Unknown intelligence stays explicitly unavailable/incomplete. Do not read global foreign arsenals for nuclear readiness (AI-001).

**Status:** Corrected bounded strategic selection and pinned personality/ordinal -> generated strategy composition are implemented/tested. Literal callback tie order, wide threat, fractional demand, strongest10, unknown intelligence and selected-cohort multi-state/reset outcomes are covered. Authorized complete dynamic facts/previous-demand/incursion memory and source-cadenced durable controller integration remain unfinished. No live behavior replacement is claimed.

## AI-024 — War-enemy selection bypasses strongest enemies and reads controller/global strength

**Source:** `ai/diplomacy/diplomat.cpp:IsBestHotwarEnemy`; `gs/gameobj/Player.cpp:GetRelativeStrength`.

**Evidence:** The weakest-enemy accumulator starts at VERY_STRONG and only updates for strictly smaller categories. If every current enemy is VERY_STRONG, no enemy is selected and every candidate passes the `weakest_enemy == -1` fallback, defeating weakest-current-enemy prioritization. The loop's self exclusion also compares the requested `foreignerId`, not the iterated `otherId`. Selection reads actual global foreign strength/treasury/buildings/wonders and prioritizes humans based on foreign controller type, which the ordinary viewer does not provide.

**Chosen mitigation:** Choose the first actual minimum among supplied current-war observations, including VERY_STRONG, with explicit source input ties. No-current-war remains the source unrestricted-candidate result. Validate actors/self-war and preserve unknown relative strength as unavailable, never zero. Use only observer-authorized strength estimates (AI-001); exclude controller-type targeting rather than acquiring unprojected metagame intelligence. This controller-type exclusion is an explicit anti-privilege/fairness deviation, not a claim that the original lacked that bias.

**Status:** Observer-relative strength comparison, bounded current-war minimum selection and source war-desire/state kernels with pinned personality/composition are implemented/tested. All-VERY_STRONG/first-tie/unknown/self/estimate and selected-cohort cases are covered. Full authorized dynamic fact/event/command/memory/controller integration remains unfinished; this is not full native diplomacy.

## AI-025 — Diplomatic history truncates round numbers and elapsed attack ages

**Source:** `ai/diplomacy/diplomattypes.h:ai::Agreement::start/end`; `Foreigner.h:m_hotwarAttackedMe/m_coldwarAttackedMe`; `foreigner.cpp:SetHotwarAttack/GetLastHotwarAttack`; `agreementmatrix.cpp:TurnsSinceLastWar/TurnsAtWar`.

**Evidence:** Agreement rounds and attack rounds are sint16, and the attack-age getter also returns sint16. A legitimate wider game round above32767 can become negative/a sentinel or produce a negative age, reversing recency/war-duration decisions. The attack getter actually computes elapsed age, not an absolute timestamp: that behavior must be retained rather than incorrectly 'fixed' a second time. Known never-attacked returns9999.

**Chosen mitigation:** Read-only own-history clock production uses checked nonnegative wider native rounds and explicit unknown/never/active/ended states; no signed16 narrowing. Retain source active-war peace0, inactive war-1, never-war peace-1, elapsed attack age and never-attacked9999. Reject contradictory/future/inverted supplied histories instead of deriving phantom ages from absent sentinel endpoints.

**Status:** Read-only own supplied-history war/peace and hot/cold attack clocks are implemented/tested at rounds40000/70000/100000, including unknowns, sentinels, ownership, contradictory inputs and a war-desire/state timeline. Complete actor-authorized event/history production and persistent diplomatic/controller integration remain unfinished.

## AI-026 — Strategic/diplomatic callback advice metadata is overwritten or mislabelled

**Source:** `ai/diplomacy/sstateevent.cpp:BuildupStrength_NextSStateEvent/SeigeCities_NextSStateEvent`; `dstateevent.cpp:MakeFriend_NextDStateEvent`.

**Evidence:** Buildup/siege assign the ADVICE string result into `state.spyStrId`, overwriting the spy text and leaving advice unset. MakeFriend copies the SPY/ADVICE/NEWS_PROVOKE_WAR identifiers, misreporting the opposite policy.

**Chosen mitigation:** Do not port those invalid raw UI callbacks/IDs. Typed strategic/diplomatic policy results identify the actual selected state; future actor-authorized diagnostics must derive correct descriptions from that state without leaking foreign private intent. No client repository/source assets are rewritten.

**Status:** Current typed policy components contain no overwritten/mislabelled source advice strings. Full owner-only controller diagnostics remain unfinished; no retail UI callback parity is claimed.

## AI-027 — Regard/trust loses severe events, has unsafe ordering/explanations and unbounded negative trust

**Source:** `ai/diplomacy/foreigner.cpp:RecomputeRegard/GetBestRegardExplain/GetEffectiveRegard`; `Foreigner.h:RegardEvent::operator>`; `diplomat.cpp:ApplyTrustChange/LogRegardEvent/GetBaseRegard`.

**Evidence:** An event that reaches/exceeds the category threshold is wholly ignored (e.g. +1000 from neutral500 fails strict `<1500`), so a larger event can have less effect than a smaller one. The sort comparator `(regard > other.regard && turn > other.turn)` is not a strict weak ordering; it also conflicts with the documented biggest-influence intent. Explain getters dereference an empty list and retain a stale overall explanation after all events expire. Effective regard returns a shared static mutable reference; trust caps only the upper bound, allowing negative trust and signed16 arithmetic wrap. Regard deltas/timestamps/durations also narrow to signed16 (AI-025). Reapplying a decay round to already-updated events can multiply decay again without a round guard.

**Chosen mitigation:** Use owned wider event state, checked source double decay/truncation, explicit one-application-per-decay-round admission and source no-decay UpdateRegard(-1). Sum each category in wider integers, cap its delta at +/-1000 rather than discarding severe events, preserve legal interior results, and clamp effective regard/trust to0..1000. Order explanations/history by descending absolute influence, newest timestamp, then explicit stable input order; empty/expired explanations are absent. Preserve source turn+1 decay protection and strict finite-duration expiry, without claiming those are one-tick lifetimes. No hidden observers receive global trust changes automatically; authorized own events must be supplied.

**Status:** Owned bounded regard/trust arithmetic, seven-category source double decay/strict duration/no-decay cadence, same-round guard, wide sums/saturation, safe explanation ordering/reset, effective/trust clamps and treaty base priorities are implemented/tested. Required pinned decay-block projection preserves known constructor zero and rejects absent/invalid blocks; selected-cohort static-policy -> regard tests pass. Complete actor-event production, identity-bound persistent diplomatic/controller integration remain unfinished.

## AI-028 — Scheduler death counters and erased-goal iterators are unsafe

**Source:** `Scheduler::Process_Squad_Changes`, `Squad::Remove_Dead_Agents`, `Scheduler::Remove_Goal`.

`Remove_Dead_Agents` returns every dead army (in sint16), but the scheduler subtracts that value from its committed-army count even when a dead army was never committed. `Prioritize_Goals` later recounts/repairs mismatches, but copying this transient invalid count and narrow arithmetic is unnecessary and unsafe. Empty/class-changed squads and stale agent references also require match cleanup. `Remove_Goal` compares an iterator after its node has been erased, which is undefined behavior even if a particular library leaves the old address comparable.

**Deviation:** recompute surviving commitments from admitted owned live armies/match references using bounded wide values; remove empty/dead/class-changed references by immutable IDs rather than copying invalid pointer/iterator lifetimes. Goal removals use explicit IDs and retain safe list chronology. No dead/foreign army can become an active resource. Owned-roster reconciliation implements/tests safe dead used/unused/both removal, class/empty/reference cleanup, supported commitment carry and invalid/flagged-complete goal removal; no pointer/iterator lifetime is ported. Complete authorized target/army producers and whole-scheduler/task integration remain unfinished.

## AI-029 — Franchise goals complete before a legal first franchise

**Source:** `CTPGoal::Get_Totally_Complete` checks `UnitPretest_CanCreateFranchise` and returns complete when `GetFranchiseTurnsRemaining() <= 0`; `CityData` constructor/`MakeFranchise`; `ArmyData::Franchise`; `Orders.txt:ORDER_FRANCHISE` and selected `Goals.txt:GOAL_FRANCHISING` (Execute ORDER_FRANCHISE).

Unfranchised cities initialize remaining turns to -1, and active franchises also use -1. The normal franchise command admits a foreign city unless its franchise owner is already the actor; it does not require a positive remaining-turn counter. The AI guard therefore deletes/completes a legal first-franchise goal on an ordinary unfranchised foreign city, instead of recognizing successful ownership of that franchise.

**Chosen exclusion:** do not port the reversed/nonsemantic remaining-turn completion guard. Use an authorized known actor-owned franchise/completed-action predicate; lack of foreign franchise intelligence remains unknown, not an invented clear target or a hidden canonical lookup. Ordinary franchise command admission remains authoritative. The observer-only total-completion kernel now implements/tests the actor-franchise predicate, explicit unknown intelligence and legal first-franchise baseline; it excludes the counter guard. Authorized live target producers, ordinary franchise tasks and full controller integration remain unfinished.

## AI-030 — Expulsion goals treat an expellable intruder as complete

**Source:** `CTPGoal::Get_Totally_Complete` returns complete for EnemySpecialUnit targets when `CanBeExpelled()` is positive; `Unit::CanBeExpelled`, `ArmyData::Expel`, `Orders.txt:ORDER_EXPEL`, selected `Goals.txt:GOAL_EXPEL`.

The unit predicate is positive eligibility (public CanBeExpelled type flag and standing outside its own owner's territory). The normal expulsion command requires at least one visible expellable foreign unit. Marking that positive condition complete prevents the intended expulsion rather than recognizing that no eligible intruder remains. The released goal call also references an army-level CanBeExpelled member absent from the supplied Army/ArmyData declarations; do not recreate that stale member/pointer dependency.

**Chosen exclusion:** retain the goal for an authorized visible expellable intruder in own territory, and complete it only on known lack of an eligible target or another independently justified completion reason. Missing foreign visibility/counts remain unknown; no hidden army census or foreign private trait read is allowed. Normal expulsion commands enforce legality. The observer-only total-completion kernel now implements/tests positive eligible-target retention, known no-target completion, own-cell/legal-target gates and explicit unknowns without that stale member. Authorized live target producers, ordinary expulsion tasks and full controller integration remain unfinished.

## AI-031 — Misc map targets attach huts to unrelated choke-point goals

**Source:** `CtpAi::AddMiscMapTargets`.

The outer strategy loop admits either GoodyHut or ChokePoint goal types. The choke branch checks GetTargetTypeChokePoint, but the subsequent hut branch only checks `cell->GetGoodyHut()!=NULL`; it adds the current goal even when that goal is choke-only. Together with the canonical whole-map scan, this can produce unrelated choke goals and reveal unseen huts.

**Chosen exclusion:** only observed/authorized hut facts may create GoodyHut-enabled goals; only authorized choke facts may create ChokePoint-enabled goals. Do not attach a hut to another target family or scan hidden canonical cells to decide which goals exist. The source map-target queue kernel now implements/tests the correct target-family guard, source family/type/cell ordering, sparse authorized positive observations, memory labels and no hidden canonical scan. Full actor-bound producers, persistent creation/lifecycle and task/controller integration remain unfinished; no activated controller parity is claimed.

## AI-032 — Needed-force selection dereferences absent strategy data

**Source:** `CTPGoal::Compute_Needed_Troop_Flow`; generated `StrategyRecord.h:Get{Offensive,Defensive,StealthAttack,Bombard,Special,Harass}Ptr` and garrison-count accessors.

The goal ForceMatch bits are used in an exact single-bit switch. Missing/compound values reach a debug-only assert with a null pointer; an absent selected optional strategy block also returns null. The subsequent force-ratio getters dereference it. Own-city garrison locals are uninitialized when optional getters return false, and the defensive/offensive sum is narrowed through signed16 setters.

**Chosen exclusion:** require exactly one supported force mode and an actually available active-strategy block, respecting generated base optional masks rather than inventing overlay presence. Explicitly require garrison facts only in the source own-city branch that consumes them; use checked wide count sums. Missing/compound/unsupported data returns an error, never a null dereference, random count, arbitrary first-bit/default or omitted army. Needed-force core and active-strategy force/count projection are implemented/tested, including all six modes, selected40 goal/default-block bindings, optional-mask behavior, absent/compound modes, missing counts and source constructor zero fields. Live fact/position-strength/task integration remains unfinished.

## AI-033 — Position-strength defender counts are never accumulated

**Source:** `CellUnitList::ComputeStrength`, used by `Squad_Strength::Set_Pos_Strength`.

The output `defend_unit_count` is set to zero and never incremented for any top-level or cargo unit, while ranged counts are accumulated. The surrounding target-strength value loop also dereferences every cell-list entry without the validity guard used by ComputeStrength. Own/cargo live statistics and foreign unknown/private statistics must not be recovered from hidden pools to reproduce these counters.

**Chosen exclusion:** the authorized position-strength producer must count supported positive-defense observed contributions explicitly, reject dangling entries, and keep incomplete/estimated foreign information labelled rather than copying an always-zero counter or unsafe pool dereference. Do not change the source strength satisfaction OR predicate to compensate for the bug. This producer/correction remains unfinished; the needed-force core only consumes explicit supplied authorized strength observations.

## AI-034 — Fuel bids ignore missing refuel destinations

**Source:** `CTPGoal::Pretest_Bid` ignores the boolean result of `CtpAi::GetNearestRefuel`; that function initializes the returned distance to -1 and returns false when no own refuel location exists. The bid compares remaining tiles with target distance plus this negative distance, discounting a nonexistent return leg and admitting a fuel-limited one-way task.

**Chosen exclusion:** known no refuel destination rejects an ordinary fuel-limited bid; unavailable own refuel intelligence remains unknown. Preserve valid native fuel/100 and sqrt-to-integer truncation and inclusive equality, but use checked wide sums rather than signed32 overflow. Nuclear direct-launch policy is separate and is not generalized into a suicide-mission exception. Observer-only bid pretests and exact pinned goal-class/land policy projection are implemented/tested, with explicit no-refuel/fuel truncation/source ceiling/return-overflow and cargo/normal early-return cases. Owned refuel selection, whole-route fuel-safe ordinary movement/loading missions and durable command-coupled restart/terminal cleanup are implemented separately; complete opportunity/scheduler/controller integration remains unfinished. Source `GetCargo`/`HasCargo`/`GetCargoMovementType` also unconditionally dereference nullable cargo lists; AI-018's admitted owned graph/pinned-capacity approach applies instead of copying those queries.

## AI-035 — Franchise lawsuit order has no native capability branch

**Source:** `ArmyData::UnitValidForOrder`; selected original `Orders.txt:ORDER_SUE_FRANCHISE` sets UnitPretest_CanSueFranchise; `ArmyData::SueFranchise/CanSue` and UnitRecord::CanSue.

The capability else-if chain never handles CanSueFranchise, so its legitimate source order always tests illegal despite a CanSue lawyer being accepted by the ordinary franchise-lawsuit mechanic. Do not copy that missing branch. Native order-capability projection must map it to the actual public CanSue ability and normal target validation, without granting an ability to other units. The schema also contains a stale CanFaithHeal flag/order without a corresponding unit capability in this released chain; do not invent an unsupported healing mechanic merely to make every admitted UI order executable. Typed public unit capability projection and the corrected source-order UnitValidForOrder helper now implement/test the real CanSue alias, all released getter mappings and selected lawyer/fighter/carrier outcomes; no healing ability is fabricated. Current Army order/target/readiness results, ordinary tasks and activated controller integration remain unfinished; this is not a completed live fix.

## AI-036 — Cargo order readiness is read from the carrier

**Source:** `ArmyData::CargoTestOrderHere` tests the cargo unit's UnitValidForOrder result but then calls `m_array[army_index].CanPerformSpecialAction`, the top-level carrier's readiness.

A spent carrier can hide a ready cargo actor and a ready carrier can make a spent cargo actor appear ready. Use the actual admitted acting cargo unit's current readiness and ordinary authoritative command validation; do not copy this mismatched index. Nullable cargo iteration is already excluded by AI-018. Optional canonical owner action history now records actual ordinary special-action spends/bombards, actual participating-army fights, birth and turn reset, preserving missing legacy history rather than inferring it. The shared own-resource observer computes each acting cargo unit's native ordered readiness independently from its carrier; spent-carrier/ready-cargo and the reverse are tested, and owner-only data never becomes foreign intelligence. The readiness producer now feeds the source Army/CargoTestOrderHere result kernels and a game/pin/revision-bound prepared own tester: actual acting-cargo readiness/capabilities, owner gold, native target-mask/range/transport/adjacency chronology and six-way result-to-bid behavior are tested without carrier substitution or nullable cargo dereferences. This completes that component's source pretest logic, not all dynamic target/entry/load fact producers, ordinary cargo action authority/tasks or full controller integration. See [actual owned readiness](docs/retail-ai-owned-readiness.md) and [native order tests](docs/retail-ai-order-tests.md).

### Native readiness import safety (server projection, not an original AI defect)

The existing server ordinary-cost projection narrows the native double SPECIAL_ACTION_MOVE_COST to an integer. Do not certify that lossy number as exact native readiness: preserve the raw double and activate the integer-threshold readiness profile only for an explicitly present, exactly representable positive integer. Missing/fractional thresholds remain unavailable to this profile; legacy ordinary cost/pin behavior is not silently migrated. A 100.75 -> 100 mis-certification runtime regression is tested. This is not blamed on original CTP2 or claimed as completed fractional-mechanics support.

## AI-037 — Position transport strength subtracts loaded cargo twice

**Source:** `Squad_Strength::Set_Pos_Strength` adds `Unit::GetCargoCapacity() - GetNumCarried()`. `UnitData::GetCargoCapacity` already returns source maximum minus current cargo count. Thus a carrier with capacity3 and two loaded units contributes -1 rather than its actual one free slot.

**Chosen exclusion:** use checked actual free capacity once (base maximum minus admitted cargo count), not another subtraction from the free-space getter. Own-agent GetCargo/owned resource observation already uses this correct formula; do not change that working source path. Full authorized POSITION strength production remains unfinished and must exclude the double subtraction alongside AI-033's defender count/invalid-entry hazards. Needed-force input cannot treat negative physical transport slots as valid observed strength.

## AI-038 — Transport qualification and loading reserve in opposite orders

**Source:** `ArmyData::NumUnitsCanMoveIntoThisTransport/CanMoveIntoThisTransport` greedily reserve slots with request members forward; `MoveIntoTransport` iterates request members backward against carrier order. It also returns TRUE even when no member was loaded.

A Medium-first/Small-second request fits a flexible-one-slot then Small-only-one-slot deck during qualification, but reversed execution can consume the flexible slot with Small and strand Medium while still reporting success. Do not copy inconsistent qualification/execution order or unconditional success. Carry one actor-bound deterministic reservation plan into ordinary per-member loading, revalidate actual free slots/compatibility and confirm accepted membership changes before task completion. A shared forward first-fit helper now serves source refuel qualification and actor-bound immutable reservations. Actual loading emits ordinary leave/embark for the SAME pairs, rechecks pending capacity/compatibility/target resource, and requires real accepted cargo membership before completion. Canonical restart after each of four actual commands and ordinary work CAS/terminal-pass cleanup pass the Medium-first/Small-second counterexample. Full rendezvous/rally/movement/scheduler transport-tail/refuel/controller orchestration remains unfinished.

## AI-039 — Refuel helpers assume unconditional foreign-city service

**Source:** `ai/ctpai.cpp:RefuelAirplane` returns for ANY city under the army; `gs/gameobj/UnitData.cpp:CheckForRefuel` refills at any city inside an unconditional `if (1)`, without owner/agreement permission checks.

**Authority exclusion:** This original global-mechanics assumption is not permission to invent foreign-city service under the shared server rules. The ordinary server refuels at owned cities/airfields or actual accepted transports. A disclosed foreign city under an aircraft therefore cannot make its AI mission claim successful refueling or suppress a needed move to an authorized owned facility. This is an explicit authority/compatibility deviation, not a claim of original compiler UB or independent proof of intended allied-city design. If ordinary shared rules later admit disclosed diplomatic refueling rights, AI eligibility must use those same rights, not hidden ownership/intelligence or AI-only grants.

**Status:** Own-facility mission begin/completion excludes the assumption; foreign-city-at-origin policy test and real multi-round owned-airfield/ordinary physical-refill acceptance pass. Complete activated opportunity/controller orchestration remains unfinished.

## AI-040 — Rally completion compares an army's position with itself

**Source:** `ai/strategy/goals/ctpgoal.cpp:CTPGoal::RallyComplete`, approximately 2259–2325. Inside the adjacent-agent loop, `adjacent_pos = ctpagent_ptr->Get_Pos()` uses the outer army instead of `ctpadjacent_ptr`. The resulting self-position test cannot establish actual neighbors. Both neighbor and total counts are `sint8`, unsafe for a large committed roster. `RallyTroops` separately uses army size to prefer matching full/partial partners; do not confuse that with `IsArmyPosFilled`, which counts actual cell units.

**Required exclusion:** Compare distinct observed own army positions, retain native at-most-one-unfilled-position and min(3, other live armies) neighbor requirements, use checked wide counts and observer-labelled current cell fullness rather than hidden foreign units. Preserve historical same-partiality partner preference/first ties and normal source rally/grouping chronology. Do not copy the typo, narrow counter wrap or claim that distance-only/ordinary movement adapters implement complete rally.

**Status:** Corrected observed completion/partner predicates and current owned cell/geometry/MP producer are implemented with sparse linear neighbor checks, explicit unknown/estimate knowledge,130-army/wrap/admission cases and hidden-enemy noninterference. Actual reverse Group_With loading uses ordinary leave/create/join with immutable task work, every-command canonical restart, true membership completion and shared physical resource exclusivity. Observed target/continent permission and strict actual-troop/value expense predicates now have a prepared own snapshot/knowledge producer. Complete gate integration, temporary-list rally pass movement/reciprocal chronology and scheduler/controller integration remain unfinished; the defective original routine is not executed. [Evidence](docs/retail-ai-owned-rally.md).

## AI-041 — Rally pass can reexecute completed or obsolete rendezvous moves

**Source:** `ai/strategy/goals/ctpgoal.cpp:CTPGoal::Execute_Task` calls `RallyTroops` whenever `Ok_To_Rally` succeeds even when `RallyComplete` was already true. `RallyTroops` queues a primary move to the partner's position, then can queue the partner back to the primary's PRE-move position (`GetRounds<=1`). During the scheduler event, `gs/events/GameEventManager.cpp:Process` returns immediately when `m_processing` is true, so these tail events do not synchronously update the positions read by the callback.

**Required exclusion:** Corrected completion must short-circuit further rally moves: already-full neighboring armies must not be forced to merge into a full cell before executing their actual goal. On ordinary command handoff, reobserve canonical rendezvous/membership before a reciprocal move; a completed co-location must not be undone by replaying a stale reciprocal destination. Adjacent partial armies moving to each other's old cells is a concrete oscillation risk, not a useful resource/decision rule to preserve. Preserve legitimate historical partner preference, current-budget checks and still-needed reciprocal movement; do not replace rally with an unrelated heuristic. This is a source-derived queued-event safety audit, not independent executable trace certification.

**Status:** Required for the full rally-pass coordinator; current corrected completion/partner predicates and actual co-located ordinary grouping body do not submit these defective full-pass move sequences. Complete pass/goal/scheduler integration remains unfinished.

The source-pure full rally-pass coordinator now short-circuits corrected completion, yields whole body requests in historical temporary-list order, waits for body outcomes, groups actual co-location before any reciprocal, and constructs legitimate counter destinations from fresh primary positions. Literal source/strict restart cases and real ordinary move/reverse-group/CAS/every-command-restart/terminal-pass scenarios exercise these exclusions. The initial scenario explicitly uses a test-only protocol envelope; the subsequent [production owned pass](docs/retail-ai-owned-rally-pass.md) binds exact original units/logical slots, actual merge receipts/physical aliases, nested ordinary bodies and root reservations/domain transitions with actual every-command restart/CAS tests. Capacity-safe reverse grouping with a surviving source is now implemented under the AI-046 exclusion below; remaining native task variants and controller orchestration are unfinished. A source reread also corrected the Go component's expense skip: native `Execute_Task` fails expense before permission/completeness. That was a port bug, not attributed to original CTP2. See [rally pass](docs/retail-ai-rally-pass.md).

## AI-042 — Non-ground city departure writes uninitialized garrison outputs

**Source:** `ai/strategy/goals/ctpgoal.cpp:CTPGoal::NeededForGarrison` returns false for a movement mask without Land/Mountain BEFORE assigning its `sint8 &new_garrison` and `double &new_garrison_strength` outputs. `FollowPathToTask` declares both locals without initialization and, for an army in a city, writes them to CityData whenever the predicate returns false. An air/sea departure can therefore overwrite cached city garrison count/strength with indeterminate values; the no-city branch's unset outputs must not be consumed either.

**Additional source chronology hazard:** `FollowPathToTask` writes the proposed city remainder BEFORE testing `first_army->Get_Can_Be_Executed()`. A cached nonexecutable actor can therefore debit the garrison cache while emitting no PerformOrderHere. This is also excluded: suppression of a body command must suppress its proposed departure update. The owned rally wrapper now carries versioned inherited/source callback execution flags independently of MP and drops a real permitted garrison proposal when that body is suppressed; a terrain-backed guarded-city regression checks this branch. Missing public terrain/land classification is not fabricated to make that fixture pass.

**Required exclusion:** Return a typed optional initialized garrison transition, with explicit current own-city state/needed state and source ground/class guards. An irrelevant army/no-city branch must not invent or mutate a cache. Use owned observer-authorized values, checked wide subtraction/products and ordinary command-coupled progress; do not copy narrow/uninitialized output parameters or foreign private city intelligence. Preserve the actual >= required count AND >= required strength departure test when relevant.

**Status:** A typed observed departure predicate now emits no update on irrelevant/blocked/unknown branches and an owned optional remaining-state proposal only for relevant permitted departures. It preserves actual DOUBLE city/government bonus and native compound-sum truncation, checked wide counts/products and explicit current/needed estimate confidence. Current ordinary adapters do not call the defective original routine or write an AI-only canonical city cache. Actual own class/top-level native ground/count/defense/current-HP/current-city facts now gate the ordinary fuel-safe goal movement adapter, using explicit identity/revision/turn/city-bound cache observations. Real compiled projector/ordinary movement/rejected+stale CAS/canonical restart tests leave the actual required reserve intact; nonmoves never emit cache deductions. Exact versioned building bonus/native ordinal + government presence pins now produce an owner-only actual effective city bonus; ordinary guarded movement consumes that current fact and rejects cached contradictions. Real compiled-rule movement now uses the actual pinned/projected bonus without fixture substitution. Actual own current/no-orders/non-transport army sums and needed three-count/slave/observer-threat*active-Defensive policy frames are now produced and consumed by ordinary guarded movement, with shared per-army truncation and explicit unknown/estimate provenance. The real ordinary acceptance case now uses produced current/needed frames rather than substituted caches, and fresh post-restart production matches its accepted remainder. Complete production cache reset/invalidation/departure cadence and task/controller sequencing remain unfinished. [Evidence](docs/retail-ai-garrison-departure.md).

## AI-043 — Flat party orders can charge the same affordable flat cost twice

**Source:** `ArmyData::ThrowParty` (2633+) checks `GetMaximumPartyCost` and enqueues `GEV_SubGold(cost)`; generic `ArmyData::ExecuteOrder` (7185, 7351–7425) separately checks and deducts `order_rec->GetGold()` on success. Released and selected `Orders.txt:ORDER_THROW_PARTY.Gold` and `Const.txt:MAX_PARTY_COST` are both500. `UnitData::ThrowParty` (4155+) does not consume its gold argument. `Gold::SubGold` (196+) asserts and clamps to zero when the second subtraction is unfunded.

Thus a wallet of500 passes BOTH individual affordability checks, but a successful event path requests500 twice. A wallet of1000 loses1000 even though the flat party maximum/order price is500. This is a source-derived unfunded/double-flat-charge safety finding, not independently executed evidence of the original designers' balance intent.

**Chosen exclusion:** the released flat party profile must use one ordinary authoritative500 payment, checked and applied once, equally for human and AI actors; never replay the duplicate generic/queued subtraction or emulate it with a private AI wallet. Differing/custom flat-cost representations require explicit admission/semantics rather than a guessed sum. Native order pretests correctly retain the admitted order's500 affordability threshold. Complete versioned ordinary special-order fee/move/effect binding is still open: the existing legacy Go party mechanic charges100 and must not be silently changed for old pins. The scoped new shared flat-party path is now implemented: explicit versioned command/order/event binding charges one pinned500 fee and order Move for human and AI actors, with actual native readiness, first-move clamping, rejected-command rollback, canonical restart/RNG and real viewer/pretest -> ordinary command -> fresh spent-pretest acceptance. Old pins still pay100; missing/differing raw maximum representations do not activate the new binding. Fuel-limited/cargo party variants and the rest of the native execution catalog remain unfinished. See [shared native party execution](docs/retail-ai-shared-party-order.md).

## AI-044 — Missing special-order event binding falls back to record zero

**Source:** `ArmyData::ExecuteOrder` (7155–7182) scans `s_orderDBToEventMap` for `Order::OrderToEvent`, asserts if no record matches, then replaces the missing ordinal with0 and reads that unrelated order record for affordability, charges and movement. If the database were empty, even that replacement is invalid.

**Chosen exclusion:** typed ordinary native-order execution must reject an absent/ambiguous/unsupported event-to-command binding instead of borrowing MOVE/record-zero price or effects. Data/order identifiers and capability tests are not proof of an executable event binding. The prepared own pretest rejects missing/unpinned order IDs, and the new ordinary flat-party binding explicitly rejects missing/ambiguous/mismatched command/order/event references without a record-zero substitute. Complete native event-to-ordinary-command execution closure is still open; do not claim that static admission alone closes it. No original-binary reproduction is claimed.

## AI-045 — Embassy event path omits the declared acting-unit action debit

**Source:** `ArmyData::EstablishEmbassy` (2558+) queues `GEV_EstablishEmbassyUnit` and returns INCOMPLETE without `AddSpecialActionUsed`; generic ExecuteOrder deducts movement/clears FIRST_MOVE only for USED_SPECIAL_ACTION_JUST_NOW members. `Unit::EstablishEmbassy` (1800), `EstablishEmbassyUnitEvent` (244) and `UnitData::EstablishEmbassy` (4129+) forward/set the relation/animation but do not set those flags or deduct movement. The released ORDER_ESTABLISH_EMBASSY declares Move100.

**Chosen exclusion:** do not create native embassy actions with free/reusable acting-unit movement/readiness merely because the callback omitted its marker. The new typed shared native embassy body must apply its declared order Move and actual used-special/first-move transition once, with the separate ALL-top-level execution readiness guard. The scoped typed native shared embassy body is now implemented: explicit independent command/order/event mapping, declared fee/Move, native ALL-top-level readiness and source peace check, actual ordinary embassy rights, first-move clamp and used-special debit. Human/AI acceptance, reject-without-partial-effects, viewer budgets/readiness, actual preview -> ordinary relation -> restart -> fresh spent pretest and unchanged party-only/legacy pins are tested. Other diplomacy/task/cargo/fuel/event orchestration remains unfinished. See [shared native embassy execution](docs/retail-ai-shared-embassy-order.md). This is source-derived, not independently traced behavior.

## SERVER-001 — Completed capability-only improvements were discarded

**Server defect, not original CTP2:** `engine.filterCompletedOneShotImprovements` classified all zero movement/yield overlays as one-shot. A real multi-round refuel mission exposed disappearance of an ordinary completed Airport after the first pass. Defense/heal/sight/radar/listening/upgrade/endgame/freight/border-only objects had the same problem. Original `gs/gameobj/TerrImproveData.cpp:Complete` instead inserts non-terraform DB improvements and creates persistent installations.

**Correction:** Preserve every actual persistent capability, not just economic yields, while still applying/removing terraform and pollution jobs once. An exhaustive reflected TileOverlay field-classification test requires future fields to be categorized rather than silently dropped. Actual multi-round movement/refill succeeds with the airport surviving every round; no fixture yield is added to hide the bug. Ordinary authority is corrected for ALL players, with no AI-only physics/resource branch. The engine and full AI suites verify this required refuel dependency.

## AI-047 — Empty-build fallback can decrement a stale production role

**Source:** `Governor::FillEmptyBuildQueues` (`ai/CityManagement/governor.cpp:2380+`) initializes `list_num` once outside its city loop. `ComputeNextBuildItem:2533` assigns a unit role through the category selectors but its final fallback (`2672`) sets only category/type to the best defense unit, leaving list_num unchanged. If an earlier city's selected role survives to a later city's fallback, the accepted defense insertion can decrement that earlier role's desired count; selector failure can instead leave MAX and skip the debit entirely. This is not intended cross-city demand sharing.

**Chosen exclusion:** Every selected unit choice carries its OWN validated source role, including explicit Defense for the permitted fallback and Freight for freight. Never carry an output parameter from an earlier city or debit any role before an actual accepted ordinary queue insertion. Failed/unavailable choices do not consume demand. Keep shared source desired counts only through explicit accepted-item chronology, not stale locals.

**Status:** Existing typed `retail.ProductionChoice.Role` and guarded fallback already avoid copying the stale role. The original governor build-policy binder now supplies the complete active ordered role/list/sequence closure, including explicit absent-getter errors and AI-012 empty-rule no-choice behavior. Actual ordinary append evidence now records the accepted command/item/EntryID/cost and exposes a strict bounded owner-only history with real PostgreSQL/JSONB acceptance; [production history evidence](docs/retail-ai-production-event-history.md). An identity/baseline/generation-bound accepted-build ledger now retains each normal request's typed role and consumes only the exact actual owner command/item/EntryID/cost/position/revision receipt. It derives desired counts once from accepted receipts, preserves signed Defense fallback0->-1 without debiting prior Air, rejects duplicate/substituted/gapped/foreign facts and persists replay/next-request changes through the next real ordinary CAS. Actual two-city queue/restart/pass acceptance proves native post-acceptance role ties and shared demand; [accepted ledger evidence](docs/retail-ai-accepted-build-ledger.md). Positive deferred build rejections now resolve an exact failed request from actual immutable own order.rejected authority after same-snapshot history drain, without debiting any role; optional explicit outcome version preserves old accepted-only work. Mixed failure/acceptance request indices and source next-city chronology persist through one ordinary CAS/restart, including actual257th rejected queue/two128-fact pages/next accepted city evidence; [deferred outcome evidence](docs/retail-ai-build-rejection-outcomes.md). Complete retained missing outcome history, native city-loop ordering, abort, first-war replacement and fresh dynamic governance remain unfinished; no accepted/rejected result is invented from absence. Source-derived finding only; independent binary verification remains deferred.

## AI-046 — Full-army grouping removes source membership before failed insertion

**Source:** `CTPAgent::Group_With` (`ai/strategy/agents/ctpagent.cpp:656`) queues every source unit in reverse order without destination capacity qualification. `ArmyGroupUnitOrderEvent` forwards to `ArmyData::GroupUnit` (`gs/gameobj/armyevent.cpp:193`, `ArmyData.cpp:812`), which calls `UnitData::ChangeArmy` (`UnitData.cpp:5316`). ChangeArmy deletes the old army reference, sets the new army ID, and ignores the result of Insert. `ArmyData::Insert` (`ArmyData.cpp:446`) asserts/returns FALSE at12 units. A transfer past capacity therefore leaves a unit claiming the destination while absent from its member array, after removing its source reference; it may also destroy the source army prematurely. This is not a legitimate completed merge or a safe partial-transfer outcome.

**Chosen exclusion:** Never detach a unit whose insertion is not reserved. Preserve the source's reverse transfer chronology only for the prefix which actually fits, and leave all remaining source members attached, referenced and reserved in their original army. A full target requests no physical transfer. Actual canonical membership of BOTH the enlarged target and surviving source proves completion of that safe body; neither source disappearance nor a fabricated count is inferred. The ordinary shared leave/join authority still validates every accepted command and never gains an AI-only stack limit.

**Status:** Implemented capacity-safe immutable reverse prefix/remainder, strict target/remaining-source validation and reservations, source-pass capacity proof and both-live-slot merge history. All144 count pairs and actual11+3 prefix/12+2 full-target cases pass. Production passes execute22/20 real ordinary commands with bad-mechanics/stale-CAS/every-command canonical restart and conserve all14 actual units; native historical next-primary chronology preserves the live excess source and IN_PROGRESS outcome. Genuine intervening remainder departure after an accepted partial join fails/clears safely; a Go terminal-roster revalidation bug was fixed, not attributed to the original source. [Evidence](docs/retail-ai-rally-capacity.md). Full controller/scheduler integration remains open. This is source-derived, not independently executed original-binary evidence.

## AI-048 — First-war governor clear/rebuild bypasses ordinary production switching loss

**Source:** `Governor::FillEmptyBuildQueues` (`ai/CityManagement/governor.cpp:2380+`) clears a nonempty robot queue on the first turn of war before calling `ComputeNextBuildItem`/`CityData::BuildUnit` (or another build insertion). `BuildQueue::Clear` (`gs/gameobj/bldque.cpp:362`) only deletes list nodes and wonder tracking; `CityData::BuildUnit:2382` calls `InsertTail:1119`, which does not change shield storage. In contrast, ordinary `CityData::ChangeCurrentlyBuildingItem:2535` (also called by the city-inventory UI) explicitly restores begin-turn production only for the same category and otherwise applies `ChangeCurrentlyBuildingItemPenalty` at2656. The AI clear/reinsert path can therefore retain all prior shields across a category switch without paying that ordinary switching loss. Clear-before-choice also destroys the queue before proving any replacement is valid; AI-012 excludes that unsafe missing-choice path.

**Chosen exclusion:** Never import the native clear-path shield preservation or restore lost shields through private AI memory. A replacement uses the SAME canonical ordinary atomic edit and head-change production-loss rules as human controllers. Quote actual eligibility against the cleared candidate queue instead of inferring replacement permission from append options. Revalidate the selected new item through ordinary authority, record only actual new insertion identities after complete edit success, and debit a typed role only from an exact accepted edit receipt. A missing/invalid replacement emits no destructive clear merely to reproduce the source's invalid fallback.

**Status:** Shared read-only replacement eligibility and a private exact actor/revision/pin/phase query are implemented without changing legacy public DTO defaults or constructing unrelated whole-map inspection indexes. Explicit replacement adapter/request persistence emits ordinary edit identities only, never supplied costs/effects/shields. Actual human and AI replacement tests both lose stored9 (or6) to the shared0 on head replacement; rejected edits retain the old queue/production/work. Actual edit journals only new EntryIDs, not retained/reordered/cleared-only rows or failed trial prefixes. Exact optional operation binding prevents an edit from masquerading as an append; canonical restart/accepted edit receipt debits Defense once. The native all-current-own-war first-turn predicate and a separately versioned explicit-boundary first-war city coordinator are now implemented: busy cities use the ordinary atomic edit, empty cities append, prior actual outcomes gate shared-demand/next-city progress and normal mode cannot silently acquire destructive semantics. Actual edit->accepted role tie->next append/restart/pass evidence is documented in [first-war pass evidence](docs/retail-ai-first-war-build-pass.md). Missing quotes/invalid choices preserve the old queue. Actual own treaty-clock/native-slot and clear-candidate dynamic producers, retained outcome/abort/global cadence and live activation remain unfinished; the test's bound first-war clocks are source fixtures, not a claim of a live timing producer. Independent binary verification remains deferred.

## DATA-001 — Local installation AI data is not unmodified retail

This is an integration/provenance hazard, not a defect in the original AI. `ctp2_released_game/ctp2_data/default/aidata/{Goals.txt,strategies.txt,BuildListSequences.txt}` contain explicit Apolyton changes from 2005–2019; `personalities.txt` also contains fields absent from the supplied original schema. The supplied original `gs/newdb/goal.cdb` does not declare `UnGroupFirst`, `InVisionRangeBonus` or `ConnectionBoni`. The bundled Orders.txt also contains `UnitPretest_CanUpgrade`, absent from original `order.cdb`; it cannot be silently admitted as original execution policy.

**Chosen mitigation:** Keep existing pinned games/import behavior unchanged. The separate Go-only original-AI admission tool uses exact copies of the six original `.cdb` schemas, preserves all admitted fields and rejects unsupported extensions rather than silently dropping them. Source hashes prove which bytes were supplied, **not** that those bytes are authentic retail assets. Original installation data still requires external provenance verification; do not derive vanilla golden strategy values from the modified local files.

**Status:** Implemented strict schema/reference admission rejects the server's modified Goals at `UnGroupFirst`. A distinct client installation now passes admission (12 files/173 records) and explicit read-only cohort/default-value tests. Its byte identity, retail-family evidence and incomplete Wine reference probe are documented in [reference-installation evidence](docs/retail-ai-reference-installation.md). Complete vendor provenance and retail decision-trace parity remain unverified. Strict original execution-order admission/projection and explicit `import-rules --retail --original-orders` now admit/pin the selected45-record cohort, while the ordinary legacy retail loader deliberately does not read/upgrade Orders.txt. Bundled original-order admission rejects UnitPretest_CanUpgrade rather than altering old imports or relaxing the source schema. All selected40 goals now bind the45 schema-closed public order records under immutable catalog/rules identities, preserving source flags/coefficients and explicit dynamic policy inputs. Authoritative target/command tasks and controller activation remain unfinished. Strict admission additionally rejects duplicate singleton assignments, broken references/inheritance cycles, integer overflow and unterminated quoted strings rather than carrying ambiguous/unsafe input forward. These are input-hardening choices, not evidence that the original decision policy has been replaced.

## Policy boundaries still requiring complete audit

AI-only resource grants, difficulty handicaps and global foreign-strength queries must be distinguished from ordinary rules shared by human players. No new AI-only grants are introduced by navigation work. Removal/versioning of existing server AI-specific difficulty bonuses has **not** been completed; do not claim the whole runtime is already cheat-free. Every further exception must identify its source, exact behavioral difference, rationale, tests and implementation status here.
