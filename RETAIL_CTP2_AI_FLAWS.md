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

**Evidence:** Settler demand indexes `m_currentUnitCount[best_unit_type]` before checking that best_unit_type is nonnegative. Freight demand divides by selected unit movement capacity before converting ceil to an integer. Missing ReadinessLevel leaves the returned local uninitialized. CtpAi::BeginTurn similarly ignores failed PublicWorksPercent/SciencePercent getters before using those locals; missing source fiscal fields are now rejected by the pinned fiscal policy rather than becoming zero or indeterminate values ([fiscal evidence](docs/retail-ai-owned-fiscal-rates.md)). A later DEFAULT sequence element with Top/Bottom can consume stale/uninitialized rank after an earlier winner. Empty sequence fallback indexes elem_num-1. The advice routine also looks up the new government for both old/new comparisons and can access -1 when none is available.

**Chosen mitigation:** Represent unavailable types/sequences explicitly; a missing settler yields no demand and no array access. Reject selected nonpositive freight capacity rather than divide by zero. Require valid configured readiness and treat DEFAULT as fallback-only without reading prior metric state. The actual owner readiness policy/ordinary bridge now preserves configured0/1/2 (including zero overlays), rejects missing/invalid configuration, requires explicit current readiness/ordinary advertisement, and recognizes actual accepted changes after canonical restart. The source support-cost comparison has an empty body: no invented economy-driven demobilization or foreign threat override is added. This completes that decision/command component, not persistent post-strategy phase cadence or all native readiness effect chronology; [evidence](docs/retail-ai-owned-readiness-policy.md). Empty sequence means no choice, not an arbitrary record. Preserve normal list order, support carry, integer division/truncation, signed in-range demand and strict comparisons; checked wide arithmetic rejects invalid numeric overflow. Any future advice port must separately validate both government identities and compare the actual current record.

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

**Status:** Checked road-neighbor and priority kernels now compare9 versus16 in the same squared units, retain the first source tie, preserve .25 threat rank*100 bonus=25, and emit only native interior path cells. Bounded public-works selection and pinned policy now connect supplied authorized non-terraform goals to actual current ordinary owner cost/permission, with a real ROAD command spending11->7 and canonical restart. [Public-works evidence](docs/retail-ai-public-works.md). Native city/road-path/continent/rank/average/improvement candidate producers, persistent phase orchestration, terraform and full governor/controller integration remain unfinished; no hidden-world average or native route parity is claimed.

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

Integration review note: earlier one-shot strategy documentation incorrectly described reloading the discovery default before EVERY NextStrategicState. The source only calls SetStrategy at Init; Next clears candidates and MERGES into current strategy. This is a GO integration/documentation mistake, not a source bug/exclusion. Versioned retained static composition now preserves unmentioned prior fields with canonical bounded last-occurrence overlay history; selected Stalin ATTACK distance-150 persists into peace/NONE while NONE correctly overwrites garrison0. [Retained strategy evidence](docs/retail-ai-retained-strategy.md). Full actor-bound memory/phase/controller remain unfinished.

## AI-024 — War-enemy selection bypasses strongest enemies and reads controller/global strength

**Source:** `ai/diplomacy/diplomat.cpp:IsBestHotwarEnemy`; `gs/gameobj/Player.cpp:GetRelativeStrength`.

**Evidence:** The weakest-enemy accumulator starts at VERY_STRONG and only updates for strictly smaller categories. If every current enemy is VERY_STRONG, no enemy is selected and every candidate passes the `weakest_enemy == -1` fallback, defeating weakest-current-enemy prioritization. The loop's self exclusion also compares the requested `foreignerId`, not the iterated `otherId`. Selection reads actual global foreign strength/treasury/buildings/wonders and prioritizes humans based on foreign controller type, which the ordinary viewer does not provide.

**Chosen mitigation:** Choose the first actual minimum among supplied current-war observations, including VERY_STRONG, with explicit source input ties. No-current-war remains the source unrestricted-candidate result. Validate actors/self-war and preserve unknown relative strength as unavailable, never zero. Use only observer-authorized strength estimates (AI-001); exclude controller-type targeting rather than acquiring unprojected metagame intelligence. This controller-type exclusion is an explicit anti-privilege/fairness deviation, not a claim that the original lacked that bias.

**Status:** Observer-relative strength comparison, bounded current-war minimum selection and source war-desire/state kernels with pinned personality/composition are implemented/tested. All-VERY_STRONG/first-tie/unknown/self/estimate and selected-cohort cases are covered. Full authorized dynamic fact/event/command/memory/controller integration remains unfinished; this is not full native diplomacy.

## AI-025 — Diplomatic history truncates round numbers and elapsed attack ages

**Source:** `ai/diplomacy/diplomattypes.h:ai::Agreement::start/end`; `Foreigner.h:m_hotwarAttackedMe/m_coldwarAttackedMe`; `foreigner.cpp:SetHotwarAttack/GetLastHotwarAttack`; `agreementmatrix.cpp:TurnsSinceLastWar/TurnsAtWar`.

**Evidence:** Agreement rounds and attack rounds are sint16, and the attack-age getter also returns sint16. A legitimate wider game round above32767 can become negative/a sentinel or produce a negative age, reversing recency/war-duration decisions. The attack getter actually computes elapsed age, not an absolute timestamp: that behavior must be retained rather than incorrectly 'fixed' a second time. Known never-attacked returns9999.

**Chosen mitigation:** Read-only own-history clock production uses checked nonnegative wider native rounds and explicit unknown/never/active/ended states; no signed16 narrowing. Retain source active-war peace0, inactive war-1, never-war peace-1, elapsed attack age and never-attacked9999. Reject contradictory/future/inverted supplied histories instead of deriving phantom ages from absent sentinel endpoints.

**Status:** Read-only own supplied-history war/peace and hot/cold attack clocks are implemented/tested at rounds40000/70000/100000, including unknowns, sentinels, ownership, contradictory inputs and a war-desire/state timeline. An explicit optional timing pin now records actual shared ordinary war transitions, independently unknown dates, repeated-declaration preservation and peace/redeclaration endpoints without signed16 narrowing or old-war migration. Owner-only complete current-war projection feeds the native first-war predicate using actual round-start (not+1), without native-slot guesses or unrelated foreign pairs. Actual ordinary declaration12 -> passes -> round13 -> produced first-war boundary -> shared replacement/restart/receipt acceptance is implemented; [live own-war timing evidence](docs/retail-ai-observed-war-history.md). Actual native research-stop proposal/acceptance/cancel clocks and current actor matrix now also retain wide dates/round-start durations without source sint16 narrowing ([stop evidence](docs/retail-ai-research-stop-agreements.md)). Full attack/ended-war/intermediate treaty event history and persistent diplomatic/controller cadence remain unfinished.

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

The same defect affects ordinary group boarding (`CTP-TRANSPORT-001`). The versioned ordinary command now computes one complete matching before changing state and reuses it in the source's reverse loading order. If the group cannot all fit, it loads none. See [exact army boarding](docs/army-boarding.md).

## CTP-PRODUCTION-001 — Paid work reports infinite wait at zero production

`CityData::HowMuchLonger` (`CityData.cpp:3796–3833`) returns the infinite-wait sentinel for zero net production before checking the paid front. `EndTurn` and `BuyFront` still fund the full head before the next owner begin. The owner-cadence forecast reports that funded work as waiting for the next owner begin (unless production is blocked, e.g. by injunction), not as stalled forever. This does not change the separate AI flaw count.

## CTP-PRODUCTION-002 — Production forecast and materials debit round differently

`CityData::HowMuchLonger` subtracts materials tax rounded up; `ComputeMaterialsPaid` truncates that amount in execution. With one shield and a 20% tax, the source estimate stalls even though execution accumulates one shield. The server uses its execution allocator for both head and candidate forecasts, excluding this mismatch.

## CTP-PRODUCTION-003 — Continuous selection leaves stale head

`CityData::ChangeCurrentlyBuildingItem` selects capitalization or infrastructure by setting a flag and clearing stored shields, but does not replace the queue head. `TryToBuild` checks that the head has the corresponding category before applying the continuous effect. The versioned server edit installs the actual selected continuous head instead. See [production queue progress](docs/production-queue-progress.md).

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

**Status:** Existing typed `retail.ProductionChoice.Role` and guarded fallback already avoid copying the stale role. The original governor build-policy binder now supplies the complete active ordered role/list/sequence closure, including explicit absent-getter errors and AI-012 empty-rule no-choice behavior. Actual ordinary append evidence now records the accepted command/item/EntryID/cost and exposes a strict bounded owner-only history with real PostgreSQL/JSONB acceptance; [production history evidence](docs/retail-ai-production-event-history.md). An identity/baseline/generation-bound accepted-build ledger now retains each normal request's typed role and consumes only the exact actual owner command/item/EntryID/cost/position/revision receipt. It derives desired counts once from accepted receipts, preserves signed Defense fallback0->-1 without debiting prior Air, rejects duplicate/substituted/gapped/foreign facts and persists replay/next-request changes through the next real ordinary CAS. Actual two-city queue/restart/pass acceptance proves native post-acceptance role ties and shared demand; [accepted ledger evidence](docs/retail-ai-accepted-build-ledger.md). Positive deferred build rejections now resolve an exact failed request from actual immutable own order.rejected authority after same-snapshot history drain, without debiting any role; optional explicit outcome version preserves old accepted-only work. Mixed failure/acceptance request indices and source next-city chronology persist through one ordinary CAS/restart, including actual257th rejected queue/two128-fact pages/next accepted city evidence; [deferred outcome evidence](docs/retail-ai-build-rejection-outcomes.md). Native city-list ordering and normal/first-war city coordinators have since been implemented with actual ordinary replacement/append/receipt/restart acceptance. A separate optional actual failed-body journal and bounded owner-only rejection-history source now retain results beyond presentation eviction, including actual129-rejection/JSONB/actor SQL/noninterference evidence; [rejection history](docs/retail-ai-command-rejection-history.md). This is a Go integration/retention gap, not an original bug. An explicit new-invocation governor consumer now retains the family cursor/frontier and sparse exact failed-body proof after same-snapshot accepted-history drain, preserving native role demand and ordinary next-city/CAS/restart through actual tracked-rejection eviction; [durable consumer evidence](docs/retail-ai-governor-rejection-history.md). Saved notification-only invocations cannot migrate and still treat eviction as unknown; old unjournaled history is not reconstructed. Retained clear/cancel/removal, abort/retry, full scheduler/global phase-age reconciliation, fresh dynamic governance and whole-controller integration remain unfinished. No accepted/rejected result is invented from absence. Source-derived finding only; independent binary verification remains deferred.

## AI-046 — Full-army grouping removes source membership before failed insertion

**Source:** `CTPAgent::Group_With` (`ai/strategy/agents/ctpagent.cpp:656`) queues every source unit in reverse order without destination capacity qualification. `ArmyGroupUnitOrderEvent` forwards to `ArmyData::GroupUnit` (`gs/gameobj/armyevent.cpp:193`, `ArmyData.cpp:812`), which calls `UnitData::ChangeArmy` (`UnitData.cpp:5316`). ChangeArmy deletes the old army reference, sets the new army ID, and ignores the result of Insert. `ArmyData::Insert` (`ArmyData.cpp:446`) asserts/returns FALSE at12 units. A transfer past capacity therefore leaves a unit claiming the destination while absent from its member array, after removing its source reference; it may also destroy the source army prematurely. This is not a legitimate completed merge or a safe partial-transfer outcome.

**Chosen exclusion:** Never detach a unit whose insertion is not reserved. Preserve the source's reverse transfer chronology only for the prefix which actually fits, and leave all remaining source members attached, referenced and reserved in their original army. A full target requests no physical transfer. Actual canonical membership of BOTH the enlarged target and surviving source proves completion of that safe body; neither source disappearance nor a fabricated count is inferred. The ordinary shared leave/join authority still validates every accepted command and never gains an AI-only stack limit.

**Status:** Implemented capacity-safe immutable reverse prefix/remainder, strict target/remaining-source validation and reservations, source-pass capacity proof and both-live-slot merge history. All144 count pairs and actual11+3 prefix/12+2 full-target cases pass. Production passes execute22/20 real ordinary commands with bad-mechanics/stale-CAS/every-command canonical restart and conserve all14 actual units; native historical next-primary chronology preserves the live excess source and IN_PROGRESS outcome. Genuine intervening remainder departure after an accepted partial join fails/clears safely; a Go terminal-roster revalidation bug was fixed, not attributed to the original source. [Evidence](docs/retail-ai-rally-capacity.md). Full controller/scheduler integration remains open. This is source-derived, not independently executed original-binary evidence.

## AI-048 — First-war governor clear/rebuild bypasses ordinary production switching loss

**Source:** `Governor::FillEmptyBuildQueues` (`ai/CityManagement/governor.cpp:2380+`) clears a nonempty robot queue on the first turn of war before calling `ComputeNextBuildItem`/`CityData::BuildUnit` (or another build insertion). `BuildQueue::Clear` (`gs/gameobj/bldque.cpp:362`) only deletes list nodes and wonder tracking; `CityData::BuildUnit:2382` calls `InsertTail:1119`, which does not change shield storage. In contrast, ordinary `CityData::ChangeCurrentlyBuildingItem:2535` (also called by the city-inventory UI) explicitly restores begin-turn production only for the same category and otherwise applies `ChangeCurrentlyBuildingItemPenalty` at2656. The AI clear/reinsert path can therefore retain all prior shields across a category switch without paying that ordinary switching loss. Clear-before-choice also destroys the queue before proving any replacement is valid; AI-012 excludes that unsafe missing-choice path.

**Chosen exclusion:** Never import the native clear-path shield preservation or restore lost shields through private AI memory. A replacement uses the SAME canonical ordinary atomic edit and head-change production-loss rules as human controllers. Quote actual eligibility against the cleared candidate queue instead of inferring replacement permission from append options. Revalidate the selected new item through ordinary authority, record only actual new insertion identities after complete edit success, and debit a typed role only from an exact accepted edit receipt. A missing/invalid replacement emits no destructive clear merely to reproduce the source's invalid fallback.

**Status:** Shared read-only replacement eligibility and a private exact actor/revision/pin/phase query are implemented without changing legacy public DTO defaults or constructing unrelated whole-map inspection indexes. Explicit replacement adapter/request persistence emits ordinary edit identities only, never supplied costs/effects/shields. Actual human and AI replacement tests both lose stored9 (or6) to the shared0 on head replacement; rejected edits retain the old queue/production/work. Actual edit journals only new EntryIDs, not retained/reordered/cleared-only rows or failed trial prefixes. Exact optional operation binding prevents an edit from masquerading as an append; canonical restart/accepted edit receipt debits Defense once. The native all-current-own-war first-turn predicate and a separately versioned explicit-boundary first-war city coordinator are now implemented: busy cities use the ordinary atomic edit, empty cities append, prior actual outcomes gate shared-demand/next-city progress and normal mode cannot silently acquire destructive semantics. Actual edit->accepted role tie->next append/restart/pass evidence is documented in [first-war pass evidence](docs/retail-ai-first-war-build-pass.md). Missing quotes/invalid choices preserve the old queue. A subsequent explicitly pinned canonical own-war timing producer now records actual ordinary transition dates, preserves legacy unknowns and publishes only the viewer's complete current own edges. Real declaration round12/duration0 -> actual next round13/duration1 -> produced boundary -> shared first-war edit/restart/receipt is now verified without supplied clock fixtures; [timing producer evidence](docs/retail-ai-observed-war-history.md). Native slot guesses are unnecessary because actual canonical neutral/self/inactive identities are filtered before the shared duration predicate. Clear-candidate dynamic producers, full retained treaty/result/abort/global cadence and live activation remain unfinished. Independent binary verification remains deferred.

## AI-049 — Governor unit demand dereferences a null empty-city army list

**Source:** `Governor::ComputeDesiredUnits` (governor.cpp:2295+ garrison loop) assigns `units_ptr = g_theWorld->GetArmyPtr(pos)` and immediately evaluates `units_ptr->Num()` without checking it. `World::GetArmyPtr` (WrlUnit.cpp:560) returns `Cell::UnitArmy` (Cell.cpp:651), which directly returns nullable `m_unit_army`. Cell construction initializes it null and removing the last army member deletes/nulls the list (Cell.cpp:213+). Cities have a separate cell reference (`World::InsertUnit`, WrlUnit.cpp:59+); an owned city does not prove an army list exists.

**Chosen exclusion:** Empty owned city cells are valid known empty OWN garrison rosters, never pointers to dereference or invented defenders. Count only actual independent own army members and own unit queue HEADS. `UnitData::SetIsInTransport` deletes the loaded unit from its army and clears army ID, so cargo is not double-counted as an independent army or cell garrison. Apply AI-001 ownership/privacy gates rather than substituting a hidden foreign census. Missing owner DTO/observer, stale own facts and unsupported off-map space membership remain unknown, not empty.

**Status:** The pure demand kernel already safely accepts empty garrison slices. A new current identity/revision/turn/pin-bound owned inventory producer now connects it to actual projection data and compiled source demand policy, with pinned DB ShieldCost/ShieldHunger overriding caller substitutes. Actual ordinary founding Z/A consumes both settlers and yields two known empty city cells without a crash. Actual leave/load/leave/load plus canonical reload gives4->2 independent units; real queue/cancellation adds/removes only the head. Foreign-byte noninterference, unknown/malformed facts, no map-size allocation growth and literal source support/cost630 are tested; [owned inventory evidence](docs/retail-ai-owned-governor-inventory.md). Remaining fresh economic/full-cell/player-buildability/freight/transport producers and complete governor/controller integration remain unfinished. Cargo-position, missing-observer/cell-uniqueness and caller-cost bugs found during development are Go-port defects, not attributed to original CTP2. Independent binary verification remains deferred.

## AI-050 — NoSlaves build pretests have a one-way settler-raider incompatibility

**Source:** `Player::CanBuildUnit` (Player.cpp:10167+) and `CityData::CanBuildUnit` (CityData.cpp:4131+) reject a candidate with SlaveRaids OR SettlerSlaveRaids if any own unit has NoSlaves. In the reverse candidate-NoSlaves branch they scan existing units only for SlaveRaids, ignoring SettlerSlaveRaids. The independent source DB bits permit a settler-only raider. That combination is denied in one pre-existing-unit insertion order but accepted in the reverse; this is a latent code defect, not a claim that the selected vanilla unit cohort contains a settler-only raider.

**Chosen exclusion:** Under the explicitly new pinned native player-build profile, use the same ordinary own-empire pretest in both directions: a basic OR settler raider conflicts with a pre-existing NoSlaves unit, and a candidate NoSlaves unit conflicts with a pre-existing basic OR settler raider (or actual own slave city). SlaveUprising is not silently treated as a raider; source global emancipation/prohibition guards remain separate. Human/AI commands share the correction; old runtime pins and the old legacy path are not migrated.

**Status:** Complete closed raw-flag admission, source projection, current canonical owner-player eligibility, owner-only versioned quote, shared ordinary append/edit pretests and governor demand consumption are implemented/tested; [player eligibility evidence](docs/retail-ai-player-buildability.md). Both controller kinds, both insertion directions and both raider variants reject in actual ordinary queue commands. No quote grants city eligibility/queue space/resources or reads a foreign army/advance census. The old server's omitted own-city slave build check is corrected for this new profile but is not blamed on original CTP2. Completion/gift/other ownership reconciliation and complete governor/controller integration remain open; this is not a universal post-event world-invariant claim. Independent binary verification remains deferred.

## AI-051 — Public-works partial-sort endpoint uses unchecked vector subscripts

**Source:** `Governor::PlaceTileImprovements` (governor.cpp:1118+) reads signed MaxEvalTileImprovements, applies MIN with queue size, then constructs `TiGoalQueue::iterator(&s_tiQueue[max_eval])`. A negative source value forms a before-start subscript; empty queues and a full evaluation range use operator[] at size rather than a valid element. Using a one-past iterator is legitimate, but obtaining it through that out-of-range vector element reference violates vector subscript bounds. This is an unsafe source construction, not a claim of an observed original-binary crash. The same loop uses unchecked signed material/reserve/spent arithmetic.

**Chosen exclusion:** Clamp positive evaluation bounds to the candidate count, reject negative index/reserve/cost policies, safely represent empty/end ranges, and use checked integer spending without borrowing public works. Preserve the original STRICT spent+cost < materials-reserve test and stop at the FIRST unaffordable goal. Use a bounded worst-first top-K heap instead of invalid references or a whole-queue sort. Source equal-utility ordering is unspecified by its comparator/std::partial_sort; choose deterministic source birth order as an explicit portable tie rule, without claiming independently certified retail tie equivalence.

**Status:** Source kernels, active original policy closure and a current ordinary non-terraform command bridge are implemented/tested; [public-works evidence](docs/retail-ai-public-works.md). Literal empty/zero/end/over-limit/negative/overflow, reserve equality/first-stop, duplicate/birth-tie cases, mathematical source-contract oracle and100-versus100000 top-K allocation checks pass. Actual source utility/cost plan accepts only ROAD4 from materials11/reserve1 before FARM6 equality, then shared body spends11->7/own overlay/canonical reload without price/effect overrides. Missing ordinary advertisements/current observations stay unknown. The subsequent shared ordinary terrain remove+add resolver now binds current observed terraform cost/time too (actual8+7=15,2+3=5,materials17->2/body/reload), without base-price guessing; [shared pricing evidence](docs/retail-ai-terraform-pricing.md). Missing projected terrain/rules remain unknown, while the existing explicit complete-catalog fallback is preserved. Native fact producers, retained phase/replay orchestration and complete governor/controller integration remain unfinished. A missing-choice utility-evaluation bug was a Go-port defect, not attributed to original CTP2. Independent binary verification remains deferred.

## AI-052 — Government setter permits the one-past DB index

**Source:** `Player::SetGovernmentType` (Player.cpp:8232+) asserts type<NumRecords, then checks `type < 0 || type > NumRecords`. Equality therefore survives the release guard immediately before `g_theGovernmentDB->Get(type)->GetEnableAdvanceIndex()` dereferences the missing record. This is an unsafe bounds condition, not an independently observed original-binary crash.

**Chosen exclusion:** Never expose/index a raw government DB ordinal or fall back to record0. Use admitted named references and an exact found-record lookup; missing government IDs reject through ordinary authority. Preserve source strategy preference order and first-success criteria separately from command permission.

**Status:** Existing Go ordinary government lookup already rejects absent records; the new actual native government preference/current-city-limit producer and immutable policy bridge use only typed found records. Source obsolete/city-threshold filters remain AI preferences, NOT extra human restrictions: source Player::SetGovernmentType checks enabling advance only, and an ordinary manual obsolete-government acceptance test preserves this distinction. Actual FIRST selection/command/canonical restart/current limit1, missing enabling-advance rejection, no-current-government default, own/foreign isolation and source first-success chronology are tested; [government evidence](docs/retail-ai-owned-government.md). Original anarchy/RNG lifecycle, persistent phase/strategy cadence and complete controller integration remain unfinished. Independent binary verification remains deferred.

## AI-053 — Research offering pruning copies partial uint32 IDs and narrows age counts

**Source:** `Advances::ResetCanResearch` (Advances.cpp:543–604): `histogram` is uint16; `possible` is uint32[], but `memmove(&possible[which], &possible[which+1], p-which-1)` supplies an ELEMENT count as a BYTE count. Remaining candidate ordinals can duplicate or become stale/partial, allowing repeated pruning of one already-disabled choice instead of preserving the intended minimum. A histogram bucket also wraps at65,536 entries. This is source-level evidence; no original-binary crash or65,536-record vanilla catalog is claimed.

**Chosen exclusion:** Safe stable deletion of original DB-ordinal slots; preserve RNG draw bounds and order for the CORRECTED deletion policy, not corrupted memory outcomes. Use bounded wide histogram counts, retained exact ages and source first/second age increments, fresh-prerequisite1000 priority, strict eligibility/cutoff and no-draw branches. No lexical reordering, inferred historical offer cache, independent AI RNG or unknown mod/network eligibility default.

**Status:** Go-only `ResetResearchOffers` state kernel implemented/tested with rank-select O(log N) removal per RNG draw, all small deletion histories, exact6/5/4 draw bounds, cutoff/double-aging/saturation/newly-enabled/zero-minimum chronology, error/cancellation/input ownership,65,536 equal-age histogram regression and aggregate prerequisite-work admission. The kernel now belongs to shared rules mechanics, not private AI authority; explicit default-mod/version/minimum/native-RNG/source-ordinal profile admission and missing-vs-zero constant import are implemented without silently establishing handler absence or activating cache policy ([profile evidence](docs/retail-ai-research-offer-profile.md)). Actual canonical ordinary per-nation offered cache, explicit fresh-player constructor boundary with known initial grant/global original RNG, earned/ruin/steal acquisition callbacks, exact current-target-only resets, canonical restart/rollback/closed admission and owner-only observation are now implemented/tested ([cache evidence](docs/retail-ai-native-research-cache.md)). Full source constructor identity/interleaving/activation, native goal search, SetResearch preference/stop-agreement/phase/controller integration remain unfinished; legacy ordinary prerequisite-only research is unchanged. [Evidence](docs/retail-ai-research-offers.md). Independent binary verification remains deferred.

## AI-054 — Recursive research-goal cycles and stale owned research after completion

**Source:** Player.cpp:10617–10665 StartResearchingAdvanceForGoal/RecursivelyStartResearching scan original immediate prerequisite order, then recurse only into LAST unmet child. Direct self entries are skipped, but no visited/path bound stops multi-record cycles. Player.cpp:10019+ resets offers after current-target acquisition and invokes the goal routine without checking its no-route result. That can leave the just-completed/OWNED research index active. Advances.cpp:283+ GrantAdvance checks range, then increments discovered/total-cost bookkeeping before SetHasAdvance's already-owned early return. This is source-level evidence, not an independently observed retail crash/trace.

**Chosen exclusion:** Iterative bounded/visited last-chain selection, source first directly offered prerequisite/last unmet child and known no-route behavior. Missing cache is unknown, never reconstructed. Preserve valid current work on a new pending goal. After completion with no offered goal route, retain the goal but clear the owned/unusable target/progress; do not invent unrelated research, duplicate discovery or science-tax changes. Legacy pins retain their pre-existing traversal; explicit native profile/cache gates the new policy.

**Status:** Go source-chain helper and actual ordinary goal/completion/restart integration implemented/tested: Z/A field-order versus lexical order, last RIGHT->A chain versus legacy LEFT->Z, explicit self skip, visited cycle/unused-cycle independence,25000-node nonrecursive path, missing-mask/version runtime RED, valid pending-goal work preservation and actual minimum1/global-RNG DIRECT->earned Z->unrelated LEFT offered/A withheld->safe empty target with DIRECT retained. Typed shared DB UI goal aliases and prepared owner choices are now implemented separately (see AI-058/[alias evidence](docs/retail-ai-research-goal-aliases.md)); source research preferences/directional agreements/current policy components are also implemented separately. Persistent early strategy/research/phase/full controller integration remains unfinished. [Evidence](docs/retail-ai-native-research-goals.md). Independent binary verification remains deferred.

## AI-055 — Research command eligibility guard exempts robot controllers

**Source:** Player.cpp:4163–4186 SetResearching checks the actual cached CanResearch mask for human/network controllers but exempts the robot controller branch. Advances.cpp:1036+ also permits direct internal SetResearching after its mod gate. Normal CtpAi::SetResearch itself uses the cache; this is a privileged entry-path guard, not evidence that every native AI research choice cheats or that an original binary exploit was observed.

**Chosen exclusion:** A separately opt-in native ordinary research command version requires actual offered-mask permission equally for human and AI. Preserve source accumulated science and pending goal on valid retargets; do not emulate a controller-type permission bypass. Existing legacy/cache-only server loss/goal-clear/options remain unchanged rather than silently migrated. Source-versus-prior-server progress semantics are not an original bug.

**Status:** Shared native command/pin admission, actual mask permission, pool/goal preservation and legitimate retarget advertisement implemented/tested; both human/AI unoffered requests reject, different offered manual/goal retargets preserve pool, missing cache is not prerequisite permission and unsupported/unbound versions reject. Source pinned expensive-first Chaotic preference -> actual native cache/ordinary body/restart and unknown non-chaotic stop history are tested without other permissions. Actual versioned ordinary stop offer/request/accept/cancel dates, explicit empty baseline/current own matrix and positively known non-chaotic choice paths are now implemented ([stop evidence](docs/retail-ai-research-stop-agreements.md)); actual fresh canonical political player indices/public pin-bound observation now resolve known source partner order without lexical/palette/controller guesses ([identity evidence](docs/retail-ai-native-player-indices.md)); old partial identities remain unknown and full new-game/phase/controller integration remains unfinished. [Evidence](docs/retail-ai-research-policy.md). Independent binary verification remains deferred.

## AI-056 — Repeated agreement cancellation rewrites ended history

**Source:** AgreementMatrix::CancelAgreement (agreementmatrix.cpp:337–357) copies each of both directional slots and unconditionally assigns end=currentRound before SetAgreement. If one opposite promise already ended while the other has been renewed, another ordinary cancellation rewrites the old observed end even though that old promise did not transition. This is source-level chronology evidence, not an independently observed binary exploit. The bad-agreement equality guard is still effective for absent slots; no absent-slot crash is invented.

**Chosen exclusion:** Visit both directional slots but record current end only for actual ACTIVE entries. Preserve an already observed end; do not create an absent agreement/end date. New actual acceptance may replace its corresponding directional row/start, as source matrix storage does, without rebinding the other row. Retain wide actual dates/durations rather than source sint16 narrowing (AI-025).

**Status:** Versioned shared ordinary offer/request terms, acceptance, cancellation, canonical current own matrix/baseline and source research-policy integration implemented/tested. Actual offer/request direction/acceptance duration0, war persistence, real year advancement, cancel/restart/LATER repeated cancel, both-direction cancellation and independent reaccept pass. Actual Lawful policy uses complete own empty/accepted matrices through real duration20/21 callbacks; foreign/date/root/privacy/closed-shape and unknown native partner-order outcomes are tested. Fresh canonical political player-slot assignment/current public observation/known partner-order policy are now implemented ([identity evidence](docs/retail-ai-native-player-indices.md)); full activation/phase/proposal/dynamic identity lifecycle/controller integration remains unfinished. [Evidence](docs/retail-ai-research-stop-agreements.md). Independent binary verification remains deferred.

## AI-057 — Materials-tax fraction round-trip truncates valid integer percentages

**Source:** CtpAi::BeginTurn passes pw_percent/100.0 to Player::SetMaterialsTax (Player.cpp:3882+), which computes sint32(m*100.0). A valid58 percentage becomes binary64 fraction0.58; multiplying produces57.999... and truncation stores57. This is a source arithmetic fixture, not an independently measured original-binary trace.

**Chosen exclusion:** Preserve the intended integer0..100 percentage through the shared ordinary PW command for all controllers. Do not replay floating round-trip loss, grant extra materials or change old integer budgets. Keep native source PW-before-science ordering and actual science-cap handling; missing source fields/current limits remain unknown. Native raw MaxScienceRate is separately retained; only exact integer fraction round-trips can be certified against actual ordinary cap, never rounding33.3 into33.

**Status:** Pinned fiscal policy/current owner quote/native rate advertisement and actual ordinary PW58 -> stored58 -> science100 -> actual government cap50 -> canonical restart/no repeated command are implemented/tested. Explicit zero overlays, all101 exact fraction certificates, missing raw rate/current/cap/quote/body/foreign data, pointer privacy and later-unknown science independence pass. Existing safe integer setter is shared by humans/AI. Full fiscal phase/script/economy/fractional/controller integration remains unfinished. [Evidence](docs/retail-ai-owned-fiscal-rates.md). Independent binary verification remains deferred.

## AI-058 — Research-goal advance indexes are not bounded by actual ownership-array size

**Source:** Player::SetResearchGoal (Player.cpp:10576+) accepts a DATABASE_ADVANCES numeric index as advance directly; Advances::HasAdvance (Advances.cpp:149+) rejects >=1000000 but does not compare positive indices with actual m_size before m_hasAdvance[index]. Thus a one-past actual advance DB index below1000000 can read outside the array. This is source analysis, not an original-binary failure trace. Negative no-enable sentinel returns TRUE intentionally and is NOT misreported as a defect.

**Chosen exclusion:** Typed immutable DB kind/record/advance lookup rejects unknown/wrong-kind/one-past-equivalent names and never falls back to record0. No-enable/already-owned/current goal choices are unavailable, not invented advance choices/bookkeeping commands. Keep source one-EnableAdvance mapping and first-offered/last-unmet chain, not arbitrary first conjunction member or city buildability restrictions.

**Status:** Explicit native DB-goal profile, closed ordinary shared human/AI command/HTTP route, actual cache/no-legacy-fallback permission, source mapping for units/buildings/wonders/governments/advances, actor-bound viewer choices and prepared linear shared-chain graph are implemented/tested. Actual all5 aliases -> DIRECT goal/offered Z/pool3/no RNG -> canonical restart, malformed/unknown/old/missing-cache rejection, irrelevant buildability/foreign byte independence and25000-node shared chain pass. Source full activation/phase/controller remain unfinished. [Evidence](docs/retail-ai-research-goal-aliases.md). Independent binary verification remains deferred.

## AI-059 — Controller-specific difficulty privileges and neutral map knowledge

**Source:** `gs/gameobj/Player.cpp:421,461–466,502+` (neutral full-world exploration; robot gold/materials and initial-advance caps/chances); `gs/utility/gameinit.cpp:400–439` (robot starter counts); `gs/gameobj/Advances.cpp:800–822`, `bldque.cpp:973,1011`, `Player.cpp:2017`, `gs/database/DiffDB.cpp:796–918` (controller-specific science/production/income with global handicap ranks); `gs/gameobj/PlayHap.cpp:111+` (robot-only military-outside-city discontent exemption).

**Finding:** These are intentional original difficulty handicaps, not alleged original crashes or unintended bugs. They create different resources/prices/knowledge solely from controller type and can make ordinary AI prices depend on hidden opponents. The requested anti-privilege contract excludes them. Source human-only science discounts are also controller-specific and cannot remain if changing controller must preserve ordinary mechanics.

**Chosen exclusion:** Explicit `DifficultyEffects.ControllerPolicy = ctp2-controller-neutral-v1` disables AI rank-dependent cost/income adjustments and human-only science discounts; preserves shared base+per-discovery science cost and exact ordinary production/net income without floating conversion. Use the human baseline initial-advance caps/chances for every controller with actual shared RNG chronology, explicit ordinary starting gold/zeroPW, and the same location compensation for all controllers regardless of human count. Preserve explicit settler overrides. Native economic peace movement also uses the same physical own-army military discontent for both controllers, without the robot exemption. Neutral initialization uses ordinary difficulty starting-gold baseline/zeroPW and receives no unobserved geography grant. Source coefficients remain captured; absent/legacy/source policies do not silently migrate.

**Status:** Opt-in immutable shared mechanics/startup dependency implemented and tested, including literal science161 instead of human97, production101 instead of AI51, exact integers above2^53, neutral8000/500 grant exclusion, identical actual startup unit rosters and actual chance/cap/restart draw chronology. Unsupported versions and overflowing new-profile research-price ranges reject (the latter is Go-port hardening, not blamed on original source). Full versioned controller/profile activation is still pending and the live heuristic is unchanged. [Evidence](docs/retail-ai-controller-privileges.md). Independent binary/vendor verification remains deferred/unverified.

**Selected native follow-up:** New `source-v1` games explicitly pin
[`ctp2-native-no-cheat-difficulty-v1`](docs/native-no-cheat-difficulty.md).
This requires the existing neutral economy and ordinary physical records,
retains source world-score thresholds and excludes both controller-specific
capital offsets. The audit also records the original unsafe and duplicate
human startup slot selection. These are scoped mechanics changes; old pins and
outstanding controller/authority acceptance stay unchanged.

## AI-060 — Trade-pact motivation guard is impossible

**Source:** `ai/diplomacy/nproposalevent.cpp:TradePact_NewProposalEvent` (approximately782–860). It returns if motivation is not MAKE_FRIEND **OR** not GOLD. The distinct enum values cannot both equal one motivation, so every call returns before the trade-pact proposal body. The later trade-share division also lacks a positive-total guard.

**Chosen exclusion:** Do not copy this unreachable membership condition. The supported typed policy must admit MAKE_FRIEND **or** GOLD with the equivalent rejecting AND, then retain all remaining source gates/chronology. Require known positive total trade before forming the source share ratio, rather than allowing zero/NaN-dependent admission. Do not invent a trade proposal from incomplete piracy/regard/trust/history facts.

**Status:** Source audited by parent and worker; the first constructor-turn diplomatic runtime does not port or execute this branch. Corrected multi-turn proposal policy and literal source fixtures are **pending implementation/review** in the diplomacy lane. Independent binary reproduction is deferred; no observed original crash is claimed. See [diplomacy evidence](docs/retail-ai-diplomacy-runtime.md).

## AI-061 — Diplomatic evaluation reads private counterpart policy and ungated attribution

**Source:** `ai/diplomacy/proposalanalysis.cpp:ComputeResult` (approximately570–577) computes OUR regard result using the OTHER diplomat's `GetReceiverRegardResult`/`GetSenderRegardResult`. `regardevent.cpp:InciteRevolution_RegardEvent` (502+), assassination/franchise/plant-nuke/underground-railway/uprising/infection callbacks similarly obtain actor ownership directly from canonical units; `Diplomat::ApplyGlobalTrustChange` (diplomat.cpp1110+) broadcasts to diplomat state without an observer disclosure gate.

**Chosen privacy exclusion:** A command's actual accepted terms/result is not permission to read another controller's current private coefficients. Keep that regard contribution unavailable unless ordinary mechanics explicitly authorize its disclosure; never substitute our own coefficient and call it source parity. Do not infer or broadcast covert actor identity from hidden canonical ownership. Record only actually owner-authorized/disclosed events. A versioned observer-policy ledger may exclude these inaccessible families explicitly, but must not certify its total as the unmodified native total or turn unknown attribution into a known zero event. Observable special-action families still require their ordinary shared disclosure/notification policy; they are not blanket-excluded.

**Status:** First actual proposal/response history retains real accepted terms while regard/trust remains explicitly unknown; no private counterpart value is read. Complete observer-policy evolution/disclosed attribution and hidden-state action/RNG noninterference tests are **pending** in the multi-turn diplomacy lane. This is an anti-privilege/privacy compatibility boundary under current shared authority, not proof that every original special action was intended to be covert or an independently observed exploit.

## AI-062 — Motivation comparator is not a strict weak ordering

**Source:** `ai/diplomacy/diplomattypes.h:Motivation::operator<` (474+) ANDs `priority<other.priority`, `type<other.type`, and `arg<other.arg`. Incomparability is not transitive. `Diplomat::SortMotivations` (diplomat.cpp2824+) passes that comparator to default `list.sort`; `GetCurrentMotivation` takes the front. No valid total/stable ordering can be certified from that invalid comparator.

**Chosen correction:** Explicit checked ASCENDING priority (source `<`, not an invented maximum/descending heuristic), preserving actual source callback insertion chronology for equal priorities and retaining typed arguments. No pointer/controller/lexical-ID tie break. This is a documented deterministic portability/correctness choice; original-binary tie equivalence is not claimed.

**Status:** Source header/sort/front audited; corrected ascending priority/stable callback chronology and Go counterexample/tie fixtures are implemented in the conservative multi-turn diplomacy core. Complete motive families/outgoing policy remain unfinished; supported subtotal/knowledge flags are not full native completeness. Do not reproduce the invalid comparator or signed16 priority wrap. Independent binary verification remains deferred.

## AI-063 — Newly active threats fail the threat-presence predicate

**Source:** `ai/diplomacy/diplomat.cpp:AddThreat:1898–1945` creates a real threat with start=current round and end=-1, then retains it when execution is deferred. `HasThreat:2066–2083` only returns true when that end is >=current round. Thus an active never-ended threat is invisible to the later follow-through query. This is source-level control-flow evidence, not an original-binary trace.

**Chosen correction:** Explicit versioned nullable end: nil means actually active, an actual end means closed under the supported protocol. Preserve source-supported closure/removal and ordered war/embargo/destroy follow-through. Never invent a timeout, outcome, random draw or declaration from missing history.

**Status:** Source audited and correction approved; full multi-turn protocol/body implementation and regression integration remain pending in the diplomacy lane. No live profile activation is claimed.

## AI-064 — A stale incursion date permanently suppresses fresh visible incursions

**Source:** `ai/diplomacy/diplomat.cpp:4715–4719` skips a foreigner's entire current incursion scan when last_incursion>=0 and last_incursion+5<current round. No future visible entry can refresh that old date because its scan is never reached.

**Chosen correction:** Remove only the stale-date scan suppression. Preserve actual current attributes-phase observation, current-round equality/once-per-round handling and war/military-pact/alliance exclusions. Attack/capture/ZOC/bombard capability requires authorized current evidence; missing cargo/territory facts do not become known absence. Do not scan a hidden global roster.

**Status:** Source finding and observer-safe producer correction approved; multi-turn event/cadence integration and full runtime acceptance remain pending in the diplomacy lane.

## AI-065 — Slave workers amplify terrain yields beyond physical utilization

**Source:** `gs/gameobj/CityData.cpp:AdjustSizeIndices:5302` passes `WorkerCount()` (5183: POP_WORKER only) to `ComputeSizeIndexes:5257`. `CollectResources:1424` adds `SlaveCount()` to the partial worker numerator. Five ordinary workers plus two slaves choose a six-worker ring but use7/6 utilization; all-slave cities amplify it further. The computed terrain result can exceed that selected terrain maximum. This is a source arithmetic finding, not an observed binary crash.

**Chosen correction:** Choose full/partial resource utilization rings from total actual terrain workers, including reserved slaves. Preserve independent PopCount city size/vision, actual influence-cell authority, source ceil boundaries and unaffected no-slave arithmetic. Check source-width totals/positive partial spans; do not create slaves or apply a blanket anti-slavery rebalance.

**Status:** Implemented in the opt-in shared native economic core; literal original11 versus corrected10, all slave splits at population7, all-slave50 bounded by physical21-yield cells, both-controller actual callbacks and canonical restart are tested. The profile remains unactivated and full native economics remains incomplete. [Evidence](docs/retail-ai-economic-forecast.md). Independent binary verification is deferred.

## AI-066 — Nuclear/nano fear reads the sender's regard toward itself

**Source:** `ai/diplomacy/diplomat.cpp:FearNukesFrom:6001+` obtains the sender diplomat, then calls `GetPublicRegard(foreignerId)` with that SAME sender ID for the `hate_us` predicate. The analogous nano fear routine repeats this self-reference. The predicate's stated relation is sender toward receiver, not sender toward self. At-war independently satisfies the earlier disjunction, so the wrong relation can be irrelevant in declared-war follow-through; no change there is inferred without evaluating dependencies.

**Chosen correction/privacy boundary:** Use the actual sender-to-receiver public relation only where ordinarily authorized, never self-regard or private receiver trust/arsenal/relative-strength queries. Actual own never-launched=false independently disproves `used_nukes` and therefore the whole fear conjunction; otherwise inaccessible receiver-dependent conditions stay unknown. Preserve independent known branches and original draw/no-draw chronology; authority-side secret peeks are not permitted just because the helper is closed.

**Status:** Source audited; no static-personality fear flag is implemented. Observer-safe follow-through and actual launch history remain pending in the diplomacy lane. This does not certify complete native fear after a launch or any original-binary behavior.

## AI-067 — Wage affordability accumulates previous candidates and skips legal minimum

**Source:** `gs/gameobj/Player.cpp:2040–2060` initializes wagesNeeded once outside a candidate-level loop, adds every city's wage requirement again on each iteration, and stops when the lowered level reaches-1 even though-2 is legal. A lower level that is actually affordable can be rejected because earlier candidates remain in the accumulator; the real minimum may never be tested.

**Chosen correction:** Under the explicit new full economic pipeline only, recompute actual own non-slave wage requirement from zero for each bounded legal candidate and lower through-2 until the actual post-city treasury covers it or the minimum is reached. Preserve source post-city timing and ordinary happiness refresh. Do not perform a second payment: the later `UnitData::SupportBuildings:4920` and `PayWages:697` wrappers are assert/return stubs, whereas the real city support already paid. No human/AI distinction, fake money or rollback/RNG change.

**Status:** Implemented in the explicit opt-in native pipeline with bounded per-candidate recomputation through-2 and real shared post-city callback tests. Parent integrates source-ordered all-city prepass/production/support/immediate income/post-treasury happiness, both controllers/restart and full/race/vet gates. Actual source per-participant/year/world-ecology/controller integration is still unfinished; no default activation or original-binary crash/trace claim.

## AI-068 — City funding re-debits a paid wage gap and mishandles sale overshoot

**Source:** `CityData.cpp:DoSupport:5775` calls PayWages then SupportBuildings. `PayWages:1918–1932` pays a negative trade gap from treasury but leaves trade negative; `SupportBuildings:1859–1887` subtracts upkeep and pays that same wage gap again. Literal gross5/wages8/upkeep0/wallet100 becomes97 then94. Its comparison `Gold < m_trade` also uses the wrong sign after entering a deficit block: a sale that makes trade positive can wipe an unrelated wallet. `Gold.cpp:SubIncome:242+` clamps negative balances (and asserts); no binary crash is inferred.

**Chosen correction:** Clear only an actually paid/saturated wage gap before building support so the same gap is paid once. Read-only projected deficits remain truthful unpaid requirements; probes do not sell/debit. Saturate only the actual remaining building deficit. Preserve the source's DB-first tied cheapest-positive-upkeep building selection and half production-cost proceeds into CITY trade. Preserve the source's automatic-sale surplus discard rather than inventing a treasury bonus; never zero an unrelated wallet or invoke a negative debit for positive trade. New full-pipeline pin only; old v1/v2 remain unchanged.

**Status:** Implemented in the opt-in shared native pipeline: literal100->97 (not94), positive-sale forfeiture without unrelated wallet wipe, DB-order maintenance sales and actual both-controller year/restart tests. Actual source per-city income/conversion receipts now survive later spending/city death without duplicate treasury credit. Manual sale is distinct, actual ordinary half-cost TREASURY payment; HTTP/current-phase management and owner-only actual Inspector->projection->body integration pass. Full per-player/world/controller acceptance remains open. Independent binary verification is deferred.

## AI-069 — Threat response overwrites sender and leaves receiver unset

**Source:** `ai/diplomacy/diplomat.cpp:ComputeThreatResponse:2279–2280` assigns `threat_response.senderId=m_playerId`, then immediately assigns `threat_response.senderId=foreignerId`; the intended receiver is never set in that initialization. This is direct source assignment evidence, not an independently observed binary failure.

**Chosen correction:** Typed native protocol threat responses retain the actual original sender/receiver direction and immutable proposal birth/generation. Do not swap original proposal orientation when constructing counters/threats, route a message to an unset party, or infer target identity from a private state object. Preserve the separately audited first-term-only threat-acceptance semantics and actual shared effects.

**Status:** Source audited and correction approved; actual protocol/ordinary message/queued physical follow-through implementation and wrong-party/generation fixtures remain pending in the diplomacy lane. No live activation or original-binary parity claim.

## AI-070 — Choke grassfire/clipping reads uninitialized scan state

**Source:** `gs/world/WrldCont.cpp:Grassfire8:675+` declares sint16 mv, compares NW against it before the later WEST assignment, and can reach increment/other boundary paths without a defining predecessor. `ClipGF:769+` initializes count/going_up only inside a successful SE-neighbor branch before reading them for other neighbors (829+). Wide propagation also uses narrow signed16 distances. This is source control-flow/width analysis, not an original-binary crash trace.

**Chosen correction:** Initialize scan locals at each supported cell, bound/saturate distances, and preserve source WEST replacement, forward/reverse scan order, initial negative-mark/clear pass and ring transition/boolean union. Public off-map boundaries are not hidden geography; incomplete current observed geometry stays unknown rather than using a canonical map fallback.

**Status:** Implemented in the bounded observer settlement/choke runtime with literal wrapped geometry, three-cell L-corner non-choke, mask/unknown admission and sparse allocation tests. An earlier Go port omission of the initial remove/clear pass was separately fixed by runtime RED; it is NOT blamed on original source. Full generic scheduler/controller and partial-map complete-policy acceptance remain unfinished. Independent binary verification stays deferred.

## AI-071 — Threatened-city nuclear launch can select an unrelated final unit

**Source:** `ai/diplomacy/diplomat.cpp:LaunchNuclearAttackOnCity:1953–1996` sets found_targeted_nuke from any nonzero target while scanning units, but breaks only on the exact requested city. If no exact match is found, the flag can remain true and tmp_unit can refer to a later wrong-target or nonnuclear unit when ExecuteMadLaunch is called. The flag therefore does not prove the selected weapon targets the threatened city. IMPORTANT: the separate wrong-pool check AI-074 currently rejects valid typed Unit handles before this selection branch; AI-071 is a latent downstream defect exposed when that check is corrected, NOT a claim the uncorrected valid-unit path currently launches at an unrelated target. This is source control-flow evidence, not an original-binary trace.

**Chosen correction:** Select an actual owned, ordinarily eligible nuclear unit bound to the exact actual permitted target; absence of an exact match is unavailable/no launch. Never retain an unrelated last iterator value, retarget another city, fabricate a weapon or grant unload/movement. Shared pending physical follow-through preserves actual target/unit/birth/pin identity and normal physical resolver legality.

**Status:** Source audited; exact-target ordinary protocol/physical follow-through implementation and wrong-target/final-unit regressions are pending in the diplomacy lane. No original-binary effect/crash claim or live activation.

## AI-072 — Foreign target-goal births assume a global canonical object census

**Source:** `ai/ctpai.cpp:CtpAi_CreateCityEvent:165–196` invokes AddForeignerGoalsForCity for every nonowner. `AddForeignerGoalsForCity:237–275` creates target City/TradeRoute/Improvement goals without an observation predicate; `AddGoalsForArmy:553–610` creates AttackUnit/SpecialUnit goals across all player schedulers using the actual army object. Later visibility/eligibility filters may restrict execution; this is source evidence of global goal-birth data, NOT an original-binary trace or a claim that every unseen goal executes.

**Chosen correction:** Explicit versioned observer-derived goal birth. Own callbacks use actual owner-authorized history; foreign target goals enter only when an authorized current/remembered observation first supplies that specific target. Record current observed-birth frontier separately from UNKNOWN actual creation history; never import foreign canonical creation IDs/sequences, fabricate an earlier birth or intermediate movement. Remembered target goals remain labelled estimates, not current existence/visibility/effect certificates. Exact immutable pending cohorts, observed loss/ownership changes and tombstones survive restart; hidden-only births cannot change goals, bids, work or RNG.

**Status:** Source/control-flow/privacy audit and bounded observer policy approved. Full all-family producer, durable discovery ledger, hidden-birth noninterference/restart/target-loss regressions and locked source/controller integration are pending in scheduler/constructor lanes. No blanket exclusion of foreign goals or live activation.

## AI-073 — Local-pollution selection count and protected-center ordinal diverge

**Source:** `CityData.cpp:DoLocalPollution:1129–1168` counts every CityInfluenceIterator position, including the center, then draws an index in that full count. `CityRadiusFunc:RADIUS_OP_KILL_TILE:2886–2935` breaks on the center BEFORE incrementing m_tilecount. Thus later ordinals shift: in nine positions with center ordinal4, draw4 affects the next noncenter position while draw8 is unreachable. This is source control-flow evidence, not an original-binary trace.

**Chosen correction:** Count every iterator position, including protected-center occurrences, consistently. The selected center has no effect; the final noncenter position is reachable. Preserve actual threshold/chance/target draw gates and normal terrain eligibility. Existing explicitly pinned server-rectangular geometry remains AI-016/021's adaptation: use its declared row/column projection, actual per-city influence membership and wrapped position multiplicity, not a fabricated source-skew ordinal claim. Foreign-city influence is not interchangeable with national ownership.

**Status:** Implemented and parent source reviewed in the opt-in economic pipeline: protected-center/final-position/competing-city/wrapped-position multiplicity literals preserve actual draw gates under the declared server-rectangular projection. The earlier unfiltered circular footprint in a preliminary Go checkpoint was a SEPARATE Go-port/fixture error, not this source defect; its purported unfiltered-source comment has been withdrawn and the corrected checkpoint is integrated. No live activation or original-binary verification claimed.

## AI-074 — Threatened nuclear launch validates a Unit against the Army pool

**Source:** `Diplomat::LaunchNuclearAttackOnCity:1953–1996` obtains tmp_unit from the player's actual m_all_units but asserts/checks `g_theArmyPool->IsValid(tmp_unit)` before testing nuclear ability or target. `ArmyPool.cpp:11` constructs its pool with the Army type tag; `ObjPool.cpp:IsValidKey:91–118` explicitly rejects a nonmatching ID type. Consequently valid typed Unit handles are skipped (and hit the debug assertion), rather than admitted as owned nuclear candidates. This source/type-check finding does not require or claim an original-binary trace. AI-071 describes the separate latent target-selection defect behind this check.

**Chosen correction:** Validate the actual owned Unit in its correct domain, independently confirm its actual nuclear ability and exact authorized target, then require normal physical resolver eligibility/resources/chronology. Do not validate a Unit through an unrelated Army identity, fabricate a weapon, bypass physical policy or preserve the broken silent no-launch behavior.

**Status:** Parent source/type-control-flow audited; ordinary typed nuclear selection, valid-unit/distinct-army/invalid-handle and wrong-target/final-iterator regressions are pending in the diplomacy/physical lanes. No live activation or original-binary certification.

## AI-075 — Out-of-fuel death exempts authoritative robot-controlled units

**Source:** `UnitData.cpp:DeductMoveCost:531–588` deducts actual NonSpaceFuelCost for NoFuelThenCrash units, attempts CheckForRefuel, and sets out_of_fuel/zero movement if fuel remains exhausted. However, AddDeath is conditional on NOT PLAYER_TYPE_ROBOT (or a local network client). Authoritative robot units therefore avoid the death applied to an equivalently exhausted human unit. This is source predicate evidence, not an original-binary comparison.

**Chosen correction:** Use the same actual raw fuel units/debit, ordinary refuel legality, exhausted-order stopping and crash/death rules for BOTH controllers. Do not preserve robot survival, grant fuel/movement, bypass cargo/space rules or substitute guessed fuel-cost units. Apply normal accepted-body chronology and journal actual outcomes; rejected/stale trials commit no mechanics or RNG.

**Status:** Parent source audit confirms the exemption. Source-unit fuel scaling/refuel/special/cargo/space/annual callback closure and both-controller accepted-failure/death/restart tests are approved and pending in the ordinary order lane. No live activation or source-binary certification.

## AI-076 — Global warming borrows an uninitialized or previous tile's coastal probability

**Source:** `gs/world/WrldPoll.cpp:World::GWPhase:409–443` declares baseProbability outside both tile loops and assigns it only for land adjacent to water and not mountain. Other land still passes that variable to GWDB.Change. The first inland tile can read an uninitialized value; inland/mountain tiles after a coastal tile inherit its bonus. Source control-flow evidence, not an original-binary trace.

**Chosen correction:** Initialize the base probability to0 separately for EACH actual eligible land tile, then apply that tile's actual coastal bonus. Preserve ordered terrain transitions and shared draw/callback chronology; never borrow a previous tile's state.

**Status:** Source independently reread; world-ecology pipeline correction and first-inland/coast-then-inland/mountain/row/RNG/restart regressions approved and pending. Separate legacy tile-sum disaster shortcuts are Go-port gaps, not this defect.

## AI-077 — Conversion selects the best actor but rolls with a different candidate's chance

**Source:** `ArmyData.cpp:ConvertCity:3110–3186` selects best_chance/best_uindex while scanning candidates, then derives its actual roll threshold from chance left by the last eligible loop candidate. It separately modifies best_chance after the derived chance is already computed, so that intended modifier does not affect the roll. Source evidence only.

**Chosen correction:** Select the actual best eligible actor under source>0/strict-tie rules, then consistently apply theology/ordinary city modifiers to THAT actor's actual chance. Preserve selected actor/death coefficients, actual global RNG and ordinary attempt costs; no unrelated-last-candidate coefficient or hidden target selection oracle.

**Status:** Source independently reread; literal distinct first/last actor/modifier, accepted-failure, both-controller/restart tests and shared body integration pending in the native order lane.

## AI-078 — Specific technology theft succeeds at the nominal failure threshold

**Source:** `UnitData.cpp:StealTechnology:3783–3947` rejects a random-theft roll with >= threshold but a specified-theft roll only with > threshold. Therefore roll0 can succeed at specificChance0, unlike the random branch. Source predicate evidence, not independent binary probability measurements.

**Chosen correction:** Both modes succeed only for roll<threshold, retaining exact raw chance/modifier scaling and actual draw/selection/death chronology. Specific technology identity must be legitimately authorized; do not expose an opponent's hidden CanAskFor technology roster to the chooser.

**Status:** Source independently reread; zero/boundary/accepted-failure/RNG/restart and ordinary shared native theft integration pending.

## AI-079 — Direct robot technology theft omits the actor mark required for movement debit

**Source:** `ArmyData.cpp:StealTechnology:1194–1250` directly returns the unit theft result for the authoritative robot path without AddSpecialActionUsed. `Unit.cpp:1763` simply forwards; `UnitData.cpp:3783–3947` does not add that actor mark, and ActionSuccessful5734 is presentation. `ArmyData.cpp:ExecuteSpecialOrder:7425–7448` debits movement only for USED_SPECIAL_ACTION_JUST_NOW. Thus the direct path can pay the order gold but omit the acting-unit special-use/movement debit. This is separate from party AI-043 and embassy AI-045.

**Chosen correction:** Mark the actual selected actor and charge the single actual source movement/fuel cost for accepted theft attempts/outcomes, identically for humans and AI. Do not charge another member, duplicate fees or allow repeat/free robot specials. Rejected/stale trials commit no mechanics or RNG.

**Status:** Source/wrapper/debit chain independently reread; native accepted success/failure/stopped-by-spies, controller equality, exact actor/fuel/cargo/restart/journal regressions and shared body integration pending. No live activation claimed.

## AI-080 — River-head search fails to reset its inner row cursor for later columns

**Source:** `gs/world/wldgen.cpp:World::NewGenerateRivers:2827–2867` sets ysrch once before the outer xsrch loop. The inner `for(;ysrch<yend;ysrch++)` exhausts that cursor in the first column; later columns are not searched. A higher eligible head in a later column is omitted. Source control-flow evidence, not an original-binary trace.

**Chosen correction:** Reset ysrch to the region start for EACH x column, preserving region order, eligibility, strict comparison/ties and normally nondrawing head selection. Validate positive cell dimensions and coordinates, preserve declared geometry adaptation and actual subsequent global terrain/river RNG chronology.

**Status:** Parent independently reread source; correction and second-column head/ineligible/row/bounds/wrap/draw-count regressions are approved and pending in native world ecology/regeneration. No legacy migration, live activation or complete-world claim.

## AI-081 — Flooding excludes valid shallow-only units from shallow-water survival

**Source:** `gs/world/WrldPoll.cpp:FloodArmies:238–263` preserves units only when GetMovementTypeSea is true; ConvertToShallowWater271 produces TERRAIN_WATER_SHALLOW. `Unit.cpp:708–718` confirms Sea and ShallowWater getters read distinct raw movement bits. A shallow-only unit can therefore be killed despite its capability matching the actual shallow result. This is source predicate/type evidence, not an original-binary trace.

**Chosen correction:** For this actual shallow flooding path, preserve units with actual Sea OR ShallowWater capability. Retain other source flood/death behavior; do not expand survival to air-only units via an unrelated generic CanEnter inference. Use actual existing mobility masks, reverse actual cell roster order and normal cargo/ownership/removal callbacks; missing capability/order remains unknown, never guessed land/lexical identity.

**Status:** Parent independently reread source; corrected ordinary world aftermath and shallow-only/sea/land/air/mixed-cargo/missing-data/restart/RNG regressions approved and pending in ecology/physical lifecycle lanes. Source phase0 versus later-phase improvement deletion is kept separate; no blanket overlay deletion or old-terrain bonus. No default activation.

## AI-082 — Flooded terrain retains stale road permission for otherwise incompatible units

**Source:** `gs/world/WrldPoll.cpp:ConvertToShallowWater:266–279` changes the terrain/movement and clears river/canal bits, but leaves road bits. `gs/world/WrlEnv.cpp:World::SetMovementType:421–429` clears ONLY the movement mask. `gs/world/cellunitlist.cpp:CellUnitList::CanEnter:37–96` accepts land-capable units from `k_MASK_ENV_ROAD` in both movement-intersection and per-member branches, without checking whether that improvement has a current-terrain effect. Thus a retained land-only road identity can confer land survival/entry after conversion to shallow water even when its actual source effect no longer applies. This is source control/data-flow evidence, not an original-binary trace. AI-081's earlier direct FloodArmies predicate is a separate branch.

**Chosen correction:** Keep source-appropriate retained improvement identities, but derive road movement/entry/yield permission from a COMPLETED actual CURRENT-terrain applicable effect. Known no effect grants none; missing required source profile remains unknown. Do not copy stale flat effects/raw road permission, blanket-delete legitimate current ocean infrastructure or convert missing data into land capability. The shared canonical source stack predicate and ordinary PW/movement/economy must use this same current-effect rule for humans and AI; actual canal-clear and city-exemption chronology remains separately audited.

**Status:** Parent independently checked the three source links; source-first shared stack/occupied-world/PW integration and stale-road/current-ocean-road/zero-intersection/cargo/source-order/restart/RNG regressions are approved and in progress. No full native world/controller activation claimed.

## AI-083 — Temporary unit visibility reads the wrong slot and leaks other viewers' bits

**Source:** `gs/gameobj/UnitData.h:VisibilityDurationArray:56–106` implements GetCurrentVisibility(player) as m_array[GetArrayIndex(player) & (1 << player)], rather than masking the selected slot's CONTENT. GetArrayIndex returns only0/1, so player>=1 always reads slot0 irrespective of its current phase; the returned full word also includes OTHER viewers' bits. `UnitData.cpp:BeginTurnVision:1869–1893` ORs that word into m_temp_visibility after advancing the viewer phase; `ForceVisibleDuration:4671–4677` supplies the per-viewer duration. This can preserve/widen unintended temporary visibility. These are source/type/data-flow findings, not an original-binary trace. The0/1 array index does NOT establish an out-of-bounds read from this expression.

**Chosen correction:** Read the actual viewer's slot, then mask ONLY that viewer's bounded unsigned bit. Implement legitimate Standard-detection map disclosure per unit/per actual viewer with expiration at the next genuine viewer BeginTurnVision callback, never a guessed global Turn+1. Keep ordinary LOS independent; removing a temporary grant must not hide an ordinarily visible unit or extend stale disclosure. No cross-viewer visibility, hidden canonical refresh, private city effects, replay resurrected unit identity or load/query-minted intelligence.

**Status:** Parent independently verified source array/caller chain; source-first normal map-disclosure producer, per-viewer actual expiry/projection/gateway, lifetime/restart/partial-callback/RNG/privacy regressions and native phase integration are in progress. Complete map/native-controller acceptance remains open; no new default activation or independent-binary claim.

## AI-084 — Fresh readiness reads an uninitialized transition delta

**Source:** `gs/gameobj/Readiness.h:30` declares double m_delta; `Readiness.cpp:MilitaryReadiness:30–42` initializes WAR/HP1.0/cost0/turnStarted-1 but not m_delta. `Player.cpp:428` constructs it and `Player.cpp:620` calls SetLevel(WAR); SetLevel's same-level early return prevents delta initialization. The first actual `Player::BeginTurnAllCities` readiness BeginTurn reads m_delta in `Readiness.cpp:72–87`, so fresh behavior depends on uninitialized memory. This is a source constructor/control-flow finding, not an original-binary run or deterministic symptom claim.

**Chosen correction:** Initialize delta to0 at the GENUINE readiness constructor, preserving exact HP1.0/WAR and source later SetLevel/BeginTurn arithmetic, thresholds and callback order. Never invent zero delta for an old snapshot with missing retained readiness history; that remains unknown. Current exact raw HP modifier is separate from rounded legacy displays, with finite/positive division guards and no guessed fallback1.

**Status:** Parent independently verified constructor, player initialization and first-read chain; source-first shared raw readiness profile/cache/getter, actual player-begin/set-level, exact-HP consumer/restart/privacy/cancellation regressions and complete native integration are in progress. No full readiness/controller/default activation claim. Professional material-support cost0 is an explicit DIFFERENT source rule, not this uninitialized delta defect.

## AI-085 — Honoring pollution accidentally clears an unrelated embargo

**Source:** `ai/diplomacy/diplomat.cpp:Execute_Proposal:1617–1626` explicitly breaks for OFFER_HONOR_POLLUTION_AGREEMENT but REQUEST_HONOR_POLLUTION_AGREEMENT falls into OFFER_END_EMBARGO and calls sender.SetEmbargo(receiver,false). An accepted pollution-honor request therefore changes a different negotiated relationship, without an end-embargo term.

**Chosen correction:** Do not perform this unrelated embargo mutation. Honor-pollution target/pact semantics come only from their actual typed accepted argument and ordinary pollution callbacks; a separate explicit end-embargo term retains its actual direction. Do not manufacture pollution compliance or resources to replace the empty source branch.

**Status:** Parent independently read the switch and excluded the fallthrough; fresh versioned full typed-term arguments/pact targets, actual execution/restart and direction/privacy regressions remain in progress. Source-only finding, not independent original-binary certification.

## AI-086 — Unit lifecycle pollution uses a presence flag and the wrong death field

**Source:** `gs/gameobj/Unit.cpp:KillUnit:97–105` and `Unit::Launch:554–558` pass NO-ARG GetLaunchPollution() to Player.AdjustEventPollution. `gs/newdb/UnitRecord.h:1402–1420` defines the no-arg getters as BOOL presence; the sint32-out-argument overload supplies the configured LaunchPollution/DeathPollution amounts. Thus a declared LaunchPollution amount of0 or100 is treated as1; death additionally reads launch rather than death configuration. `Player.cpp:AdjustEventPollution:7146` accumulates the actual enabled player's current event history.

**Chosen correction:** In the explicitly selected new shared lifecycle-pollution profile, actual death uses configured raw DeathPollution, and a genuine launch-pollution callback uses configured raw LaunchPollution, not presence1 or a death-to-launch fallback. Capture actual source presence/defaults and raw signed amounts; explicit0 stays0. Missing old native metadata stays unknown. Preflight signed overflow and cancellation before publishing; preserve one canonical event history and ordinary human/AI authority.

**Reachability boundary:** ArmyData::Launch queues GEV_LaunchUnit, whose audited map/vision/space/reentry body does not call the otherwise unreferenced Unit::Launch pollution helper. Correcting that helper is NOT evidence that ordinary space launch invokes it. Do not add a new space-launch charge merely because an unused helper exists, nor conflate it with nuclear launch flags. Full ordinary death also requires the actual root-owner/world removal before recursive reverse cargo deaths, with final pool/army cleanup afterward; preapplying pollution then old postorder physics is not full source callback parity.

**Status:** Parent independently verified both call sites and generated overloads; raw metadata/event adjustment and full shared two-stage death integration/regressions are in progress. Intentional field/amount correction is documented explicitly; no original-binary trace claimed. Existing legacy pins retain their prior rules.

### Audited non-defect: nano-weapon disarm classification

Do NOT replace DisbandNanoWeapons' CreateParks predicate with NanoTerror based on names. `diplomat.cpp:5491–5528` and `ArmyData::CountNanoUnits:8621–8634` consistently classify CreateParks units as nano weapons. The actual Eco-Ranger CreateParks action is Nanite Cleansing (released unit/Great Library description), distinct from cybernetic NanoTerror infection. Retain the intentional weapon classification and actual reverse source roster/truncating reduction, rather than introducing a false correction.

## AI-087 — Neutral support budget relieves cost without removing units

**Source:** `gs/gameobj/Readiness.cpp:KillUnitsOverBudget:287–304` sets IgnoreUnsupport and subtracts each selected nonprofessional's cost, but encloses the actual NO_MAT_SUPPORT Kill in `if (0 != m_owner)`. Neutral0 therefore receives ledger relief while retaining the live unsupported unit. The later professional fallback has no corresponding owner0 guard; professional material-support cost0 is an intentional DIFFERENT source rule. `Player.cpp:2128–2129` invokes the budget callback only after its real first-city flag clears; that genuine history gate must not be lost.

**Chosen correction:** For the explicitly selected new ordinary material/readiness profile, apply the same actual budget removal to neutral0 as other participants. Keep actual source army/member selection/ties, the first-city-history gate and exactly-once ledger relief under IgnoreUnsupport; retain positive actual removal callbacks/journals and normal human/AI mechanics. Never infer removal from a decreased cost or invent resource relief. Existing unselected pins retain their prior behavior.

**Status:** Parent independently verified the subtraction/owner guard/professional branch and active caller. Full actual readiness ledger/budget/death callbacks, source0 first-city/capture reachability tests, restart/privacy/cancellation and native-game integration remain in progress. No independent original-binary/default-game trigger trace claimed.

## AI-088 — Trade routing inherits an inadmissible terrain heuristic and disables relaxation

**Source:** `robot/pathing/TradeAstar.cpp:29–55` permits payer-explored cells and uses `ceil(World::CalcTerrainFreightCost)`. `gs/world/wldgen.cpp:1984` returns the constant5, not terrain movement cost. Inherited `Astar::EstimateFutureCost` (`robot/pathing/astar.cpp:110–174`) instead reads the world's nearby terrain movement minimum and multiplies by distance. This is neither the trade edge-cost lower bound nor restricted to authorized explored terrain. The normal already-seen-node cost improvement is disabled under `#if 0` at556+, so a cheaper discovered route need not relax an existing node. This is source-level analysis, not a binary shortest-path trace.

**Chosen correction:** The fresh shared route profile uses payer-explored eligibility, actual float32 freight5/orthogonal0.95 costs, a known-only admissible heuristic (zero is permitted), and proper cheaper-path relaxation. Use the explicitly declared server rectangular/wrapping projection and portable source-neighbor birth-order ties, not a claim of original skew-coordinate/heap tie identity. Hidden terrain must not affect path choice, cost, command or RNG; AI-001 also applies. Old pins remain unchanged.

**Status:** Parent independently inspected the active cost, heuristic and disabled relaxation. Corrected shared explored-only source-direction Dijkstra/float32 pathfinding, proper tiny-wrap duplicate-edge relaxation, multi-waypoint/nearest transport-cost literals, prepared ownership/concurrency and hidden-terrain/enemy noninterference are implemented under the new explicit profile; see [trader/path evidence](docs/retail-ai-native-traders.md). Ordinary route creation/membership/income/restart and native-game acceptance remain in progress; no independent-binary certification claimed.

## AI-089 — Pending trade-path installation loses cell membership and waypoints

**Source:** `gs/gameobj/TradeRouteData.cpp:GeneratePath:206–267` registers actual cell route objects only for path positions1 through end, excluding the source position. `SetPath:266–275` copies the pending full path but ignores its waypoint argument; no active writer populates `m_setWayPoints`. `BeginTurn:278–293` removes old cell memberships and replaces the path/waypoints, but never re-adds the route to the new cells. Geometric path and actual cell objects therefore diverge, affecting Trade environment flags and consumers such as piracy/infection.

**Chosen correction:** In the explicitly new shared route profile, preserve validated pending waypoints and atomically remove old memberships, install the new path and register the new actual cell objects in source order (positions1 onward). Keep path and actual membership separate authorities; do not hydrate missing old membership from a path. Preserve other routes and retain the Trade bit until the last actual member is removed. Use the same cell/environment authority as ordinary public works and city callbacks, not an independent inferred bit store.

**Status:** Parent independently verified both missing writes and the source insertion/removal loops. Actual route lifecycle, membership/currentness, ordinary callback and restart/privacy tests remain in progress. No original-binary trace claimed.

## AI-090 — Removing a trade route can dereference a null cell object array

**Source:** `gs/world/Cell.cpp:DelTradeRoute:470–489` guards the first object-array access but, when no route remains, calls `m_objects->Num()` without a null check. The cell constructor initializes `m_objects=NULL` (`Cell.cpp:111`). `TradeRouteData::RemoveFromCells:129–139` visits the source position as well, although generation does not insert that route there; empty/missing-object removal is therefore not proven to have an allocated array. This is an unsafe source path, not a claim of an independently observed retail crash.

**Chosen correction:** Treat a genuinely known empty/missing object array safely; removing an absent route must not dereference it or erase another route's Trade permission. Preserve source object order and normal lifecycle callbacks. Unknown old canonical membership remains unknown, not automatically initialized as empty.

**Status:** Parent independently verified constructor, removal and generation call sites. The fresh shared cell/route kernel must exclude this crash path; implementation and ordinary lifecycle regression acceptance remain in progress.

## AI-091 — City-name usage wraps after 255 uses

**Source:** `gs/gameobj/CivilisationData.h:32` stores each name's use count as `uint8`. `CivilisationData.cpp:GetAnyCityName:168–190` chooses a strict least-used source-order entry; `GetCityName:205–217` derives its suffix from that count; `UseCityName:231–235` increments without checking overflow. At256 uses the count wraps to0, losing naming history and potentially repeatedly favoring that entry over other names with high counts. The separate ReleaseCityName method has no active external caller in the supplied source search. This is source arithmetic/control-flow evidence, not a retail-binary or default-game trigger trace.

**Chosen correction:** A fresh explicitly selected shared founding/name-history profile retains wider checked usage counters and rejects overflow before publication instead of wrapping. Genuine constructor initializes the actual source-name array once; loss/rename do not manufacture a reset or reconstruct prior usage from current names. Preserve source order, actual capital-name rules, legitimate current-name checks and suffix semantics below overflow. Old pins/history remain unchanged; missing old counts stay unknown.

**Status:** Parent independently verified storage, selection, suffix, increment and call sites. The strategic lane has unactivated source-name constructor/kernel WIP with wider counters; full ordinary CreateCity/founding, overflow atomicity and history/restart acceptance remain required. No complete naming/body or native-game certification is claimed.

## AI-092 — Deferred city population creation reaches zero-divided growth

**Source:** `gs/gameobj/CityData.cpp` initializes food delta0 at256 and population0 at297. `Initialize:452–464` queues MakePop at the global tail, then synchronously calls CalculateGrowthRate at579. Its nonnegative-food branch divides food delta by PopCount and converts the result to sint32 (`CalculateGrowthRate:1531–1580`). Inside an already processing CreateCity event the queued population callback is deferred, so this reaches0/0 and an undefined NaN-to-integer conversion. Outside event processing the MakePop may drain first; this is not a claim that every startup city or a retail binary crashes.

**Chosen correction:** In the fresh native constructor's genuine population0/food-delta0 interval, retain growth0 until the actual population/resource callback. Do not fabricate population1, food, forecast or an early MakePop. Preserve positive-population growth and public positive-population state validation; malformed or unproven zero-population cases fail before publication. Both controllers use the same source creation trial and real global tail.

**Status:** Parent independently verified the constructor fields, queued MakePop, immediate growth call and division. Full CreateCity/tail implementation and regression acceptance remain in progress; no native-game or independent-binary certification is claimed.

## AI-093 — Kill-list cleanup uses source capacity for a length-sized temporary

**Source:** `robot/aibackdoor/dynarr.h:639–675` copies exactly `m_nElements` objects into a new temporary, kills that logical prefix forward, then calls `DelPointers` through `m_maxElements` rather than the temporary's length. Capacity grows geometrically (`Insert:371`), so a three-member list may have capacity4 but only three temporary objects. `Player::ResetAllMovement` (`gs/gameobj/Player.cpp:1808–1830`) uses this method for deferred out-of-fuel deaths. The separate `robotcom/backdoor/DynArr.h:592–627` has the same bound error. `Unit` inherits `ID::DelPointers`, whose body is empty; that does not justify forming an out-of-array object reference, but no concrete memory access, release-binary crash or runtime failure is claimed from the empty cleanup alone.

**Chosen correction:** Iterate only the actual captured logical death IDs in source forward order, after every unit's reset callback. Do not copy capacity or perform raw pointer cleanup. If a real earlier carrier death already removed a later cargo ID, do not dispatch death twice. All effects/support/pollution use the shared normal death kernel in the same owned trial; failure/cancellation publishes no earlier resets or deaths.

**Status:** Implemented in the explicitly selected shared reset kernel. Source-backed tests kill exactly three actual units in birth order (not lexical order), verify support and signed death pollution exactly once and compare canonical restart/reexecution. Cargo refueling retains the computed movement, and a later actual death-pollution overflow rolls back all earlier resets. The full PlayerBegin/event-dispatch join and native-game acceptance remain open; this is not independent binary verification.

## AI-094 — Resource-route creation does not reject a nonlocal missing resource

**Source:** `gs/gameobj/Player.cpp:3299–3312` handles insufficient resource supply only when `!sourceCity.HasResource(resource) && sourceCity.CD()->IsLocalResource(resource)`. `CityData.cpp:3473–3481` defines these as collecting>selling and collecting>0 respectively. With collecting0, both predicates are false and route creation continues instead of rejecting unavailable supply. Active `PlayerEvent.cpp:SendGoodEvent:541–558` forwards the queued request without a new supply guard. `TradePool::Create:50–80` then inserts the route and calls CityData::AddTradeRoute, whose assert/conditional source-side selling increment (`CityData.cpp:1962–1970`) cannot establish nonexistent supply. RecalculateResources at4505 is empty. The ordinary deferred event can outlive the resource state on which the request was selected; no malformed-network-only path or retail-binary crash is asserted.

**Chosen correction:** New ordinary source resource-route creation must require actual retained collecting>selling supply at execution, not current visible goods, an earlier quote, absence of a local-resource flag or arbitrary resource selection. Missing supply history is unknown, never zero or permission. Legitimate replacement of an oversold local route must use the real old-route removal and global deferred SendGood chronology; no free resource, transport or immediate replacement is invented.

**Status:** Independently source-verified while implementing the shared trade dependencies. The selected source profile currently rejects still-unimplemented route bodies instead of executing legacy fallback (`d59f6ac`), so it does not reproduce this permissive creation branch. Positive ordinary route/resource-counter/tail/history acceptance remains required; this audit is not that implementation or independent binary verification.

## AI-095 — Current good-distance search stops using the initial world's presence count

**Source:** `CityData.cpp:5652–5664` initializes `goodsToFind` from retained `World::GetGoodValue` values (only goods present during `ComputeGoodsValues` are <=MAX_GOOD_VALUE). Its callback at5637–5649 accepts ANY current first encountered good, not just that initial set. `WorldDistance.cpp:103–139/151–159` stops after that many successful callbacks. A later newly added near good can therefore consume an old-good hit slot, ending the search before a farther still-present good is reached. Conversely, later removal of an originally present good can exhaust the queue with positive hits outstanding, reaching an assertion on an expected current-map condition. Existing city distance arrays are intentionally retained; this finding concerns a newly constructed city's actual search, not a license to refresh old city caches or initial global prices.

**Chosen correction:** Prepare the actual current complete canonical good/cost graph once; count its distinct actual current good IDs, capture their source-cost nearest distances and represent actual current absence as known0. Do not truncate using retained initial presence or fail/assert for legitimate later absence. Keep source World::FDMove's positive entering-cell costs INCLUDING the source cell, no freight/diagonal/geometric/visibility discount. Check source integer conversion instead of wrapping. Retain resulting city arrays for the city's lifetime; missing old arrays remain unknown.

**Status:** Implemented in the shared prepared good-distance kernel with literal changed-map A/B initial +new nearer C (all three found), removed-B known0, source-inclusive weighted costs, cancellation/ownership/strict-source-input tests. Fresh city integration and full feature gates are recorded in the good-distance checklist. Source-only finding, no retail-binary crash or external verification claim.

## AI-096 — Projected science queries publish resource-counter changes

**Source:** `CityData.cpp:5916–5949` saves terrain/science/trade/wage scalars, calls `CollectResources()` and `DoSupport(true)`/`SplitScience(true)`, then restores those scalars. `CollectResources:1371–1414` clears/repopulates actual `m_collectingResources`; this is NOT among the restored fields. Thus the purported projected read can change collecting supply subsequently consulted by HasResource3473/route creation. This is reachable through `Advances::GetProjectedScience:942–958`, active map analysis (`mapanalysis.cpp:242`) and UI science (`sciencewin.cpp:1381`); it is not merely a malformed private call. After an ordinary map/population change, querying can update mechanical supply while not querying leaves earlier callback counters. No binary behavior or crash is asserted.

**Chosen correction:** All forecast/projected-science calculations use owned prepared immutable snapshots/results. Only genuine ordinary collection/size/resource-route callbacks publish retained city supply. Do not silently invoke those setters from a read, pretend the old counters were always current, or fabricate old history from a visible/deduplicated city goods list.

**Status:** Shared Go native forecasts already avoid original mutation; the new retained supply child makes this invariant explicit. Canonical-before/after forecast and independent pure collection tests preserve actual constructor counters; actual production callback updates collecting, with restart/clone/unknown/probe/context guards. Remaining size/route/endpoint counter callbacks and full source/controller acceptance remain required. Source-only finding, independent external verification deferred.

## AI-097 — Agreement affordability omits FIRST requests and cumulative obligations

**Source:** `Diplomat::CanAfford` in `ai/diplomacy/diplomat.cpp:1376–1402` tests FIRST/SECOND offers separately against the same original sender reserve, not their sum. The third check tests SECOND REQUEST while reading FIRST argument; there is no corresponding FIRST REQUEST check. `Execute_Agreement:1405–1419` calls this once before executing FIRST then SECOND. Gold effects at1558–1586 each compute MIN(amount,current reserve) and enqueue GLOBAL TAIL SubGold/AddGold; while inside an active event, multiple terms can therefore quote the same un-debited reserve before those tails execute. Gold::SubGold196–204 later asserts/clamps an insufficient balance, but the previously quoted recipient additions are separate events. Outside-event immediate draining can instead deliver silently truncated terms. Neither behavior is a valid atomic acceptance of the full agreement. No retail binary reproduction is claimed.

**Chosen correction:** The same ordinary human/AI authority preflights ALL original-party outgoing obligations cumulatively against original reserves, including FIRST REQUEST, before enacting any term. Incoming money cannot finance otherwise unaffordable acceptance; no partial/clamped agreement, free money, borrowed funds or private AI wallet. Validate source signed32 amounts and recipient/intermediate signed32 balances; reject overflow atomically rather than reproducing source Gold overflow resets.

**Status:** Recovered shared typed gold terms implement cumulative/FIRST-request guards and original counter/threat orientation; actual ordinary combined-obligation rejection/both-controller/four-mode/restart/SQL tests pass. Parent review found and fixed a distinct Go-port gap: the recovered recipient overflow guard used host MaxInt instead of source MaxInt32. A real accepted-payment runtime RED now rejects MaxInt32 recipient+1 without partial state/events. Nonfinancial terms do not acquire an irrelevant treasury-range gate. Full source controller/game/whole-turn acceptance remains required.

## AI-098 — An old border-incursion date disables future attribute scans

**Source:** `Diplomat::UpdateAttributes` in `ai/diplomacy/diplomat.cpp:4715–4719` skips the foreign army scan whenever an existing last-incursion date plus5 is LESS than the current source round. Thus a date1 still permits scanning at6 but disables this detector from7 onward; merely waiting longer never re-enables it. `Foreigner::BeginTurn:217–222` resets trade/tribute totals, not this retained date. The scan at4737–4764 is the path that would refresh it for a visible threatening army in owned territory. The separate movement/regard writer (`regardevent.cpp:145`) can refresh the date in some cases, so this finding does not claim all later incursions are globally undetectable. No retail binary reproduction is claimed.

**Chosen correction:** Age is not permission to stop observing current visible threats. Keep actual contact, war/alliance/pact, current visibility/territory and threatening-army predicates, and update the source-round stamp when a genuine observed incursion occurs. Do not inspect hidden armies, fabricate a recent date, or replace it with logical server time.

**Status:** The recovered canonical attribute adapter does not reproduce the reversed age cutoff. Complete source-army/cargo characterization, attribute summaries and actual callback-graph acceptance remain required; this source-only exclusion is not a declaration that those larger mechanics are complete.

## AI-099 — Live-city destructor cleanup advances through shrinking route arrays

**Source:** `CityData::~CityData` in `gs/gameobj/CityData.cpp:329–347` has a branch for an invalid home city OR a still-valid home whose CD is this object. Both route loops advance a forward index while testing the current Num(). With a live home, TradeRoute::RemoveAllReferences (`TradeRoute.cpp:46–67`) calls CityData::DelTradeRoute (`CityData.cpp:1988–2026`), and DynamicArray::Del/DelIndex shifts remaining entries and decrements length (`robot/aibackdoor/dynarr.h:476–500,563–574`; same semantics in robotcom/backdoor). Removing index0 of two references therefore moves the second to0 and ends the loop at index1. UnitData::Serialize2434–2438 explicitly deletes an existing city-data object before replacing it, so this live cleanup branch is distinct from ordinary pool deletion. IMPORTANT: GameObj_Delete222–248 unlinks the pool object BEFORE invoking its destructor; in that ordinary invalid-home path callbacks need not shrink the dying home's own arrays. This finding does NOT claim every ordinary city death skips routes or a reproduced binary failure.

**Chosen correction:** Controlled Go city cleanup runs while endpoints are still valid, captures their actual ordered lists and removes backwards, source then destination, rather than transplanting the unsafe forward loop. Complete every route/endpoint/cell/payer callback and actual first-trader death; do not drop route slices or reset counters to hide leftovers.

**Status:** New native route lifecycle/disband tests remove two incoming resource routes and both real traders with no orphan endpoints/cells/counters. Full ownership/war/embargo/annual/global-session integration remains required. Source-only finding; external verification deferred.

## AI-100 — City good-distance arrays are destroyed with scalar delete

**Source:** `CityData.cpp:325,612,621` allocates m_distanceToGood with `new sint32[...]`; the destructor at353–355 uses scalar `delete m_distanceToGood`, not `delete[]`. In C++ that allocation/deallocation mismatch is undefined behavior. No particular retail allocator crash is claimed.

**Chosen correction/status:** The shared Go implementation retains owned city-lifetime slices with checked constructor/clone/restart semantics and automatic memory ownership, not an emulation of mismatched manual deletion. No source asset/code was changed. This exclusion does not replace required city/route/source-game acceptance.

## AI-101 — City-extortion candidate success is unreachable

**Source:** `ai/diplomacy/diplomat.cpp:5901–5946` (`CanExtortCityFrom`) walks the receiver's cities backwards and checks exploration, value ceiling, founder-dependent risk threshold and observed risk. After all candidate checks pass it executes an unconditional `break`, followed by `return true` inside the loop; success is unreachable and the function returns false at its end. `nproposalevent.cpp:2148` immediately rejects this false result, so this source branch cannot issue the qualifying city demand. This is a source control-flow finding, not an independently reproduced retail-binary behavior.

**Chosen correction:** Do not transplant the unconditional break or substitute an always-false implementation. The eventual native source selector must return the first qualifying reverse-source-order city, using authorized explored-city/value/risk observations and the original founder thresholds; missing observations remain unavailable rather than reading a hidden city census.

**Status:** Audited while checking the source diplomatic dependency graph. Full authentic city-demand target selection/issuance and all38 source-family acceptance remain unfinished and unactivated; existing generic protocol/body components do not prove this callback implemented. This explicit exclusion is required when finishing it, not a claim a nonexistent live selector was fixed.

## AI-102 — Lawsuit callback records the victim as its own cold-war attacker

**Source:** `ai/diplomacy/regardevent.cpp:Lawsuit_RegardEvent` (approximately786–827). The callback extracts `attack_owner` from the acting unit and `victim` from the target cell's first unit. It then obtains the VICTIM diplomat and calls `victim_diplomat.SetColdwarAttack(victim, ...)`, writing the victim's SELF foreigner slot instead of the acting owner's. The subsequent policy lookup and regard event correctly use `attack_owner`, making the inconsistent attack-history key explicit. No binary reproduction or universal empty-cell crash is claimed; target-cell validity depends on the event producer.

**Chosen correction:** Do not copy the self-key write. An implemented source lawsuit attack-history producer must use the actual target owner as observer and the legitimately attributed acting owner as the foreigner key, with a genuine source-round event stamp. Self-targets/absent targets must not fabricate a foreigner. A hidden, unattributed actor remains unknown rather than being disclosed from canonical units.

**Status:** Audited during source attack-history supplier review. The current Go lawsuit mechanics do not reproduce this source self-key write; authentic source cold/hot attack clocks, lawsuit attribution and the complete regard/violation/global-event bridge remain unfinished. This is an explicit exclusion for the required implementation, not a claim that an unimplemented source producer has passed game acceptance.

## AI-103 — DB-improvement deletion ignores the requested record and skips later cleanup

**Source:** `gs/world/Cell.cpp:RemoveDBImprovement949–959` never reads its `type` argument; its reverse loop deletes EVERY object tagged as a DB improvement. `World::CutImprovements` in `WrlEnv.cpp822–833` explicitly loops over the first reverse-source-order DB record, performs THAT record's border teardown, and then requests its removal. The first removal unexpectedly empties all DB records, so per-record border removal for any other border-producing records cannot run. `GetDBImprovement974–988` confirms the reverse encounter order. The observed supplied call sites intend to clear the whole array eventually; this finding is the incorrect per-record operation and potentially skipped border consequences, not a claim they intended to retain all other improvements forever. No binary border reproduction is claimed.

**Chosen correction:** Remove exactly the requested, valid DB record, preserving unrelated mixed cell entries and all independent ENV/category/movement/cost caches until their actual callbacks run. CutImprovements must visit EACH record and its real consequences in source encounter order. Do not fix this by deleting a border/installation flag without actual ownership/pool/tree callbacks.

**Status:** The new shared native deletion primitive and eligible KillTile/CutImprovements kernels exclude this ignored-type deletion. Tests cover unrelated road/tunnel/DB records and trade-route entries, valid absent-record idempotence, independent cache retention and rejected mutation rollback. Actual installation-tree and positive-border teardown remain explicitly unavailable; their source/ownership suppliers must be implemented before whole source nuclear/destruction acceptance. Native global event/RNG/ordinary-CAS integration is still unfinished and unactivated.

## AI-104 — Opportunity bombardment's adjacent city scan ignores current sight

`CtpAi::BombardAdjacentEnemies` (`ai/ctpai.cpp:2250`) reads the adjacent city and its owner directly from the world before testing war and queuing a bombard order. Its separate field-army loop explicitly checks unit visibility. The server's native opportunity selection requires current tile sight and unit detection, and never treats undisclosed city ownership as an attack candidate.

## AI-105 — Gaia countdown wraps and can reuse another catalog's duration

`GaiaController::StartCountdown` (`gs/gameobj/gaiacontroller.cpp:875`) narrows the global round plus duration to signed 16 bits. This can turn a live countdown into a negative sentinel. `TotalCountdownTurns` caches the maximum globally in a static instead of binding it to the loaded endgame database. The native server calculates the maximum from the locked game’s pinned catalog and rejects signed 32-bit overflow.

## AI-106 — Public-works sorting can use an uninitialized or out-of-bounds limit

`Governor::PlaceTileImprovements` (`ai/CityManagement/governor.cpp:1119`) reads `max_eval` without initializing it if the optional strategy getter does not supply a value. It then takes the address of `s_tiQueue[max_eval]`, including when the queue is empty or `max_eval` equals its size. The server requires a known nonnegative strategy bound and uses bounded iteration over the actual ranked candidates.

## CTP-STARTUP-001 — Fallback government can inherit another government's fiscal basis

`gs/gameobj/Player.cpp:609–626` initializes science and readiness before switching the no-eligible-government case to government 0. The selected new-game policy binds them to the actual fallback instead, while preserving the source's earlier social-slider initialization. This is a source failure-path inconsistency, not a default-installation reproduction or an AI-policy flaw. See [new-game fiscal initialization](docs/player-fiscal-initialization.md) for citations and the scope of the correction.

## DATA-001 — Local installation AI data is not unmodified retail

This is an integration/provenance hazard, not a defect in the original AI. `ctp2_released_game/ctp2_data/default/aidata/{Goals.txt,strategies.txt,BuildListSequences.txt}` contain explicit Apolyton changes from 2005–2019; `personalities.txt` also contains fields absent from the supplied original schema. The supplied original `gs/newdb/goal.cdb` does not declare `UnGroupFirst`, `InVisionRangeBonus` or `ConnectionBoni`. The bundled Orders.txt also contains `UnitPretest_CanUpgrade`, absent from original `order.cdb`; it cannot be silently admitted as original execution policy.

**Chosen mitigation:** Keep existing pinned games/import behavior unchanged. The separate Go-only original-AI admission tool uses exact copies of the six original `.cdb` schemas, preserves all admitted fields and rejects unsupported extensions rather than silently dropping them. Source hashes prove which bytes were supplied, **not** that those bytes are authentic retail assets. Original installation data still requires external provenance verification; do not derive vanilla golden strategy values from the modified local files.

**Status:** Implemented strict schema/reference admission rejects the server's modified Goals at `UnGroupFirst`. A distinct client installation now passes admission (12 files/173 records) and explicit read-only cohort/default-value tests. Its byte identity, retail-family evidence and incomplete Wine reference probe are documented in [reference-installation evidence](docs/retail-ai-reference-installation.md). Complete vendor provenance and retail decision-trace parity remain unverified. Strict original execution-order admission/projection and explicit `import-rules --retail --original-orders` now admit/pin the selected45-record cohort, while the ordinary legacy retail loader deliberately does not read/upgrade Orders.txt. Bundled original-order admission rejects UnitPretest_CanUpgrade rather than altering old imports or relaxing the source schema. All selected40 goals now bind the45 schema-closed public order records under immutable catalog/rules identities, preserving source flags/coefficients and explicit dynamic policy inputs. Authoritative target/command tasks and controller activation remain unfinished. Strict admission additionally rejects duplicate singleton assignments, broken references/inheritance cycles, integer overflow and unterminated quoted strings rather than carrying ambiguous/unsafe input forward. These are input-hardening choices, not evidence that the original decision policy has been replaced.

## Source defects excluded by the opt-in controller

These are static source findings under the selected profiles, not claims of retail-binary reproduction or completion of the affected subsystems. Paths below are relative to the released source tree.

| ID | Original defect and source | Server exclusion |
| --- | --- | --- |
| CTP-COMBAT-001 | `CombatField::FindOpponents` in `CTP2Combat.cpp:582–613` checks the current row again inside the candidate loop. | Check candidate-row occupancy before alignment. |
| CTP-COMBAT-007 | `buildingutil.cpp:458–489` reads land offense when calculating water or air offense. | Use the greatest applicable raw bonus for each pinned defender movement category. |
| CTP-COMBAT-008 | `CityData.cpp:2713–2742` uses all-building defense in the no-walls lookup and omits government scaling. `UnitData.cpp:3514` computes wall reduction without applying it to the wall component. | Separate wall and nonwall defense, scale both consistently, and bound reduction to the wall contribution. |
| CTP-COMBAT-011 | `UnitData.cpp:3560–3570` applies the positive-defense guard to land only due to operator precedence. | Require a positive bonus for every supported terrain match. |
| CTP-COMBAT-012 | `UnitData.cpp:3614–3616` multiplies defense by a mounted-bonus boolean instead of the numeric coefficient. | Use the pinned numeric coefficient, retaining fractions. |
| CTP-SUPPORT-001 | `Player.cpp:2325–2349` disables the owner guard on trade-route wonder gold. | Use routes whose actual source city belongs to the recipient in selected native-source support. |
| CTP-TURN-001 | `PlayerEvent.cpp:138–188` dereferences missing Gaia SLIC announcements. | No unchecked dereference; skip the announcement path only with known script absence. |
| CTP-CAPITAL-001 | `Player.cpp:8199–8205` destroys the newly installed Capitol bits when registering the same capital. | Remove old Capitol bits only if the capital city changes. |
| CTP-MAP-001 | `mapanalysis.cpp:789–811` searches all empire-center slots and can return self or an empty slot. | Use proved eligible foreign observations only; distinguish no eligible peer from missing intelligence. |
| CTP-DIP-001 | `diplomat.cpp:3796–3816` reuses a global best candidate across deferred peer callbacks. | Compute the candidate set per peer. |
| CTP-DIP-003 | `diplomat.cpp:2928–2934` tests the sender's same response for `THREATEN` and `!= ACCEPT`; the second check cannot detect receiver acceptance. | Never infer rejection from this predicate; supported terminal outcomes use actual response evidence. Broader threat continuation remains open. |
| CTP-DIP-004 | `foreigner.cpp:57` initializes last border incursion to `-1`; `sstateevent.cpp:154–160` subtracts it from the current round, making an early war look like a recent invasion. | Keep never, unknown and dated incursions separate; an observed dated event is required for a positive invasion predicate. |
| CTP-DIP-005 | `diplomat.cpp:782–811` resets the World Union clock only inside the valid-leader branch: losing the coalition can leave a stale victory deadline. | Clear the clock when the actual qualifying leader or coverage is lost; re-evaluate live eligibility at publication. Never inherit a victory from an expired alliance. |
| CTP-BARB-001 | `barbarians.cpp:238–242` uses `continue` within the single-human walk's player loop, so other normal empires' visible cells do not veto a spawn center. `ChooseUnitType` and `AddBarbarians` also assume nonempty rank and positive `max-1` random bounds. | Check all normal players' current sight in both annual site searches; a missing unit choice or nonpositive count bound cannot draw from an empty range. Keep the original bounded search and do not retry after a chosen center fails placement. |
| CTP-SCORE-001 | `Score.cpp:170,217` multiplies retained strength and population by 100 in signed 32-bit arithmetic before dividing. A representable total does not prove the numerator fits. | Check the numerator before division and do not publish a winner from an overflowing share. Preserve source truncation for admitted values. |
| CTP-GOVERNOR-001 | `governor.cpp:139–153,1952–2150,3394` can read uninitialized freight demand for humans who do not run the robot trade callback. | Initialize genuine birth demand to zero; later real trade work may update it. Do not backfill old history. |
| CTP-PRODUCTION-004 | `bldque.cpp:427–433,1553–1560` can admit a last-citizen settler build for a robot, and the host/profile exceptions can waive its food and population payment. With the exemption off, admitting it can instead trigger `CityData::ChangePopulation`'s city death. | Require and charge an actual citizen and the source food debit for ordinary native settler production regardless of controller. Never let a normal build consume a city's last citizen. |
| CTP-POLLUTION-001 | `Pollution.cpp:534–579` and `motivationevent.cpp:396–442` collapse no disaster and an imminent disaster into zero rounds. | Distinguish known inactive, active, and unknown forecasts; do not issue a false imminent warning. |
| CTP-STRENGTH-001 | `Strengths.cpp:121–124` and `SimpleDynArr.h:33–36` index before the array when the initial history is empty. | Return known zero only for admitted empty birth history; leave missing history unknown. |
| CTP-VALUE-001 | `CityData.cpp:5118–5165` accumulates valuation into signed 32-bit stock without checking the sum. | Sum in a wider accumulator and reject unrepresentable totals. |
| CTP-RUSHBUY-002 | `CityData.cpp:3705` converts overtime to signed 32-bit before checking range; `Gold.cpp:320–324` accumulates unchecked spending. `ctpai.cpp:2720–2730` can also add a sort bonus to the empty-front `INT_MAX` sentinel. | Check price and spending before mutation; do not evaluate an empty production front as a rush candidate. |
| CTP-VISION-002 | `UnitData.cpp:3075–3079` negates visibility before masking the actor bit. | Do not import the predicate; installation retirement requires its own admitted visibility callback. |

## Policy boundary at opt-in activation

New `source-v1` games select AI-059's controller-neutral shared difficulty and startup policy; `TestNativeProductionPinSelectsNoCheatDifficultyPolicy` exercises that pin. This does not replace the default controller or rewrite existing games. [Difficulty exclusions](docs/native-no-cheat-difficulty.md) distinguish shared costs from controller-only grants; [the decision audit](plans/checklists/decision-policy-acceptance.md) distinguishes estimates from foreign private statistics. Earlier status notes describe the stage at which each finding was recorded, not evidence of binary equivalence. Record the source, difference, rationale, evidence and implementation status of future exceptions here.
