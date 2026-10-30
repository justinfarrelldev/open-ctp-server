# Own economic forecast / ordinary population bridge

## Status and scope

**Bounded integration intermediate, explicitly approved by the parent. NOT native economic numerical parity, a complete governor, or activated controller.** The new producer computes fresh economics from actual ordinary shared mechanics instead of accepting supplied city income/yield/happiness numbers. Native algorithms consume those facts through an owner-only query boundary. Native PopDB/CitySizeDB/global-happiness imports and full ordinary native economics remain unfinished.

Parent integration adds the authenticated prepared service source described below. The primary fresh-economic/population requirement remains open: this shared intermediate is not native numerical parity or an activated governor.

## Shared-v1 cash correctness follow-up

Parent review found that the original bridge's pretax gold/wage probes did **not** close actual `advanceTreasury` science/conversion/difficulty/other-income/upkeep bookkeeping. The earlier projected168/174 claims below are withdrawn: they described the pure model, not actual treasury. This was a Go integration defect, not an original CTP2 flaw.

`OwnEconomicForecast.CashAvailable` is explicitly false under shared-v1. `OwnedSliderAssessment` exposes separate `KnownTests`/`Tests` and actual resource `NetProduction`; its monetary `Assessment` pointer stays nil and whole `Known` stays false. Source slider optimization aborts with `ErrEconomicForecastUnavailable` instead of turning unknown cash into a zero/passed/failed gold test. Independent food/production/happiness and specialist benefit probes remain usable. A forged shared-v1 cash certificate rejects.

New server-compatibility fixtures exercise actual `cityYieldWithRuntime` -> `advanceTreasury`: three G20 cells minus wages12 yield gold48, treasury100 ->148 at science0,124 at50,100 at100. Actual current `nationSciencePercent(nil, -1)` is100 (not a guessed50); nil therefore also gives100. These are shared server results, not native numerical parity. Source-first cash availability missing-field RED and genuine runtime `Known=true/projected168` regression preceded the fix; logs `/tmp/ctp-shared-cash-{red,runtime-red,green}.log`.

## Source review and deliberate boundary

Read-only source root: `/home/justi/Projects/open-ctp-server/ctp2/ctp2_source_code/ctp2_code`.

- `ai/CityManagement/governor.cpp`: `SetSliders` (318), `TestSliderSettings` (745), `AssignPopulations`/`GetMatchingPopAssignment`/`AssignPopulation` (1485–1818), entertainer bounds and minimum food workers (1820+).
- `gs/gameobj/CityData.cpp`: `ComputeGrossProduction` (1177), `ProcessProduction` (1229), `CollectResources` (1371), `ProcessFood`/`EatFood` (1466/1508), `GetWagesNeeded` (1938), `CalcHappiness` (2337), `GetValue` (5118), `ChangeSpecialists`/`ComputeSizeIndexes`/`GetBestSpecialist` (5218/5257/5285), `CollectOtherTrade` (5815).
- `gs/gameobj/PlayHap.cpp`: unitless social levels -> raw per-person workday/wages/rations (148–204); `gs/newdb/{pop,citysize}.cdb`.
- Existing shared `cities.go`, `forecasts.go`, `inspection.go`, fiscal/governor bridges and source retail slider/specialist tests were inspected for reuse.

The source's absolute specialist-benefit chronology and expectation-minus-delta slider conversion are retained through the existing corrected kernels (AI-014/015). No new original-defect candidate is claimed. The two review bugs fixed here were Go boundary bugs: accepting current counts contradictory to the owner DTO, and demanding an irrelevant unknown other city for a one-city assignment.

Shared economics still uses fixed specialist yields 3/3/2/3, entertainer +2, fixed social rates, ordered worked tiles with a free center, integer happiness, legacy crime/franchise arithmetic and stored current franchise receipts. Those are **not** certified native coefficients/semantics. Shared-v1's wage metric is the actual shared wage debit, not an asserted native `GetWagesNeeded` result. Signed net gold restores explicit wage/upkeep costs after actual crime arithmetic, before the existing live-gold clamp, so assessment does not charge them twice. The forecast performs no random riot trial and makes no future-turn promise.

## APIs / integration handoff

### Explicit shared population pin

`rules.RuntimeRules.PopulationVersion = rules.SharedPopulationVersion` (`ctp-shared-conserved-population-v1`) opts into:

1. Ordinary `set-specialists` rejects slave creation/removal and checked overassignment, equally for human and AI controllers.
2. The ordinary runtime city-yield path limits worked tiles to actual population minus discretionary specialists. Reserved slaves remain terrain workers; existing ordered `WorkedTileIDs` and free city center remain unchanged.

No command payload can activate this version. Unsupported versions reject compilation. Empty old version remains omitted and unmigrated; old ordinary slave reassignment and worked-tile arithmetic remain unchanged. This pin is not defaulted by import or startup and must not be relabeled as a native economic profile.

### Canonical owner-only producer

`(*engine.Inspector).OwnEconomicForecast(ctx, engine.OwnEconomicForecastRequest) (*engine.OwnEconomicForecast, error)`.

- Prepare/reuse one Inspector for an **immutable canonical snapshot**. Inspector itself must never be passed into AI. This method does not clone/reindex the map or call `Apply` per candidate; it copies only city/nation record slices and candidate-owned maps/pointers. Shared calculation helpers still perform their existing scans.
- Request binds `Version=engine.SharedEconomicForecastVersion`, `PlayerID`, `Revision`, `Turn`, `RulesHash`.
- `Social *EconomicSocialSettings` contains optional actual unitless levels (-2..2), not deltas. Nil uses explicit current stored values; missing any current level returns nil, not guessed zero.
- Empty `CityID` requests all current own cities. Nonempty ID restricts returned city facts to that own city. Non-nil `Specialists` is an absolute candidate map; nil retains current counts. Reserved slaves must be preserved.
- Result echoes an independently owned request, actual social settings, own treasury/current franchise receipts/readiness cost, and own city population/counts/produced+net food/gross+net production/gross+pre-explicit-cost net gold/wages/upkeep/happiness. These gold probes are NOT a projected-cash certificate: `CashAvailable=false`.
- `OwnEconomicCityForecast.NativeMetrics` has explicit nullable `Value`, `GrossProduction`, `GrowthRate`, `GrossGold`, `Happiness`. **Every one is nil under shared-v1.** Do not use `Yield`, shared integer happiness or a zero fallback for native strategic requirements.
- Legacy/unpinned/missing-policy/shared-nation cases return nil unavailable. Stale/foreign-city/malformed requests fail. The producer never computes a foreign-city forecast to refresh franchise income.

### Authenticated prepared service source

`ai.EconomicForecastSourceFactory.PrepareEconomicForecastSource(ctx, identity, revision, turn)` is implemented by `service.AIGateway`. It authenticates the active server-controlled actor, supported controller pins, exact game/rules/catalog/revision/turn and nonterminal snapshot. It returns only `ai.EconomicForecastSource`, never canonical State/Inspector. Each quote binds the same identity and request snapshot; a foreign city fails. Existing public specialist advertisements remain unchanged.

Preparation decodes one canonical aggregate and builds one immutable Inspector for the ENTIRE source search. `engine.NewInspectorContext` checks cancellation before/after rule preparation and during index construction. Candidate quotes reuse the same prepared index; they never reread the database or reindex the whole map. The private AI aggregate reader now uses `store.ReadAggregateContext`, preserving the exact SQL/admission contract while cancelling in the driver as well as around decoding. Nil contexts fail instead of panicking. The adapter retains no mutable global per-game cache; ordinary submission still requires current mechanics/work CAS, not the old quote's permission.

Service tests prove one database read across repeated/concurrent owned quotes, returned-map ownership, exact identity/staleness/terminal rejection and no foreign-city quote. The blocked-query mock exposed a genuine Go integration RED (one-second uncancellable read), followed by GREEN. A separate genuine nil-context panic RED precedes its guard. Actual disposable PostgreSQL exercises the exact aggregate query against connection-local temporary fixtures with `pg_sleep(2)` and a40ms context deadline; cancellation returns `context.DeadlineExceeded`, not the full wait. This is SQL/transport evidence, not native economic or complete-game acceptance.

### AI consumers

- `AssessOwnedSliderEconomy(ctx, input, source, setting, expectations, policy)` converts expectation-minus-delta, requests a fresh actual empire candidate and verifies exact echoed request/complete own roster/current counts. It returns separate `{KnownTests, Tests, NetProduction}` for source resource predicates. Shared-v1 has `Known=false`, `Assessment=nil` because actual monetary flow is unavailable; it no longer calls the pure supplied-number monetary assessment on incomplete pretax facts.
- `OwnedSliderEvaluator(...)` prepares the own roster once per search and returns a `retail.SliderEvaluator` for native minimum/fit/best search. Unknown economics returns `ErrEconomicForecastUnavailable`, never zero/failed tests. Per-candidate response admission remains strict.
- `PlanOwnedPopulation(ctx, input, source, cityID, *OwnedPopulationBounds, retail.SpecialistRule)` prepares the own roster once, obtains actual population/slaves/current counts, and supplies absolute fresh probes to `retail.AssignSpecialists`. It selects produced food / gross production / gross commerce for the source metric-specific tests. Only an exact advertised ordinary specialist action produces a closed `SetSpecialistsPayload`; accepted unchanged assignments emit no command.
- **Remaining explicit inputs:** population bounds/availability and rule/rank choice, active slider expectations/policy and phase. Nil bounds remain unknown. These are not claimed as produced native facts. Caller still owns retained native city order/phase/cursor and attaches existing ordinary command/work CAS; the planner does not persist successful proposals or emit bookkeeping noops.

## Next native pipeline group — exact missing closure

Do not add another renamed supplied-number kernel. Extend pinned import and ordinary shared execution together, then populate native metric pointers only when the complete corresponding path is supported:

1. Preserve source-ordinal Pop records: `EnableAdvance`, Science, Happiness, Food, Production, Commerce and actual best-specialist availability/chronology. Native `GetBestSpecialist >0` assignment condition differs from a generic supported-role flag.
2. Preserve ordered CitySize Population, SquaredRadius, IntRadius, VisionRadius, MaxWorkers, GrowthRate, MinGrowthRate, MaxSurplusFood, BaseOvercrowding, BaseMaxPop. Port actual source worker utilization/full+partial influence-cell sums, checked wrap geometry and ownership-authorized cell yields. Native `CollectResources` uses ceil(utilization * partial sum), not an ordered worked-tile cap.
3. Capture raw Const `UnitWorkday`, `BaseWorkday`, `UnitWages`, `BaseWages`, `UnitRations`, `BaseRations`, RiotLevel, VeryHappyThreshold, FranchiseEffect and infection/conversion coefficients with presence, not rounded legacy percentages. Use actual raw Government FoodCoef/ProductionCoef/GoldCoef and source social/happiness coefficients.
4. `ProcessFood`: building bonus compound assignment truncation, wonder ceil, farmer addition, government ceil, crime floor. `GetFoodRequired` excludes slaves; current shared consumption does not. `EatFood` only derives consumed/delta, never subtracts stored food during probes.
5. `ComputeGrossProduction`/`ProcessProduction`: workday -> building/feat/wonder -> government -> laborer -> infection -> crime ceil -> franchise ceil, preserving each rounding boundary. Reuse for ordinary human and AI economics, not a private forecast-only native balance.
6. `CollectOtherTrade(TRUE,FALSE)`: resource gold versus actual route gold, ordered building/feat/gold-per-citizen/merchant/government/capitalization/conversion/crime pipeline, no external treasury mutations. Native gross gold is not a synonym for shared final Yield.Gold.
7. Real `Happy::CalcHappiness`/crime/derived previous-current chronology with fractional happiness, owner-authorized current causes, no mutation/RNG probes. Source growth `CalculateGrowthRate` needs the exact food delta and CitySize growth/overcrowding/max-pop path.
8. Native `GetValue`: effective admitted building production costs + nonobsolete built-wonder costs + current shields + current trade + route gold. Stored production or shared Yield alone is not this value. Independent native metric availability must remain explicit until this complete own source path exists.
9. Produce native entertainer/food-worker/max-worker bounds and availability, match actual active population rules/own ranks, and connect retained ordinary slider/population phases and city order. No hidden global rank/census fallback. Then add source numeric fixtures plus actual ordinary years/restart/replay/CAS/SQL boundary evidence as relevant, not self-comparison.

## TDD, review and evidence

All new implementation is Go. Exact logs in `/tmp/ctp-economic-forecast-*.log`:

- `go test ./internal/gameplay/engine -run 'TestEconomicForecast|TestSharedPopulation' -count=1`: missing-API compile RED before implementation (`engine-red`), then literal GREEN (`engine-green`). Test fixture review corrected free-center/slave-worker expected values and shared base happiness before GREEN; these were fixture errors, not original defects.
- `go test ./internal/gameplay/rules -run TestSharedPopulationVersion -count=1`: missing-version-field compile RED (`rules-red`), then GREEN.
- `go test ./internal/gameplay/ai -run 'TestOwnedEconomicForecast|TestOwnedPopulation' -count=1`: missing-API compile RED (`ai-red`), then GREEN (`ai-green`). An unused fixture import was removed before recording clean missing-API RED; a noncanonical fixture work JSON key order was fixed, not claimed as product regression.
- Genuine runtime RED: `TestOwnedPopulationCurrentCountsCannotBeSubstituted` (`current-red`), fixed by exact current DTO/count admission. Genuine runtime RED: `TestOwnedPopulationIgnoresIrrelevantUnknownOtherCity` (`irrelevant-red`), fixed with branch-specific current ownership knowledge; incomplete empire assessment remains unknown.
- Native metric unavailability API had missing-field compile RED (`native-unavailable-red`), then GREEN. Foreign-private-byte independence, both-controller ordinary rules, malformed/extra-authority/unadvertised/missing/canceled callbacks and legacy arithmetic are review invariants, not fabricated REDs.
- Literal integrated case, turn12: four F4/P2/G20 cells -> gross production8/gold80/wages12/the original pure model predicted treasury168; source delta+2 maps actual -2 -> production11/cost6 and the original pure model predicted174. **Neither prediction was actual authoritative cash; both claims are withdrawn by the cash correctness follow-up above.** Farmer1 replaces F4 with3 and is rejected; laborer1 replaces P2 with3 and is selected. Real ordinary bad slave reassignment commits neither work nor mechanics; good body commits slaves1/laborer1 plus sequence1, stale CAS rejects, canonical restart preserves food17/shields11/RNG and fresh planning emits no repeat.
- Final GREEN: `CTP_ORIGINAL_AI_INSTALLATION=/home/justi/Projects/ctp-client/ctp2 CTP_AI_HISTORY_POSTGRES_DSN=<provided local PostgreSQL16 DSN> go test ./... -count=1` (`final-full`); same environment with `go test -race ./internal/gameplay/ai ./internal/gameplay/engine ./internal/gameplay/rules ./internal/gameplay/visibility -count=1` (`final-race`); `go vet ./...` (`final-vet`); `git diff --check`. Initial vet identified one unkeyed external struct in the new fixture, fixed to keyed fields before final GREEN. Initial full run failed only stale shared freeze and absent ignored worktree assets. Parent approved a read-only ignored ctp2 symlink and temporary local freeze regeneration/count305 for validation; shared freeze files are reverted before commit. The full run includes existing actual PostgreSQL actor-history tests via the supplied DSN; this lane adds no SQL write/read boundary and does not claim those existing tests as new population SQL evidence.

Cash-fix validation: focused engine/AI tests, focused race tests and vet pass before the separate atomic fix commit. Parent integration validates the combined worker cash fix and prepared transport with fresh selected-installation `go test ./... -count=1`, race tests for AI/engine/rules/service/store/visibility, `go vet ./...`, disposable PostgreSQL16 and exact330-file production freeze. Logs: `/tmp/ctp-economic-integrated-{all,race,vet}.log`, source runtime RED/GREEN logs `/tmp/ctp-economic-source-*`, nil-context RED `/tmp/ctp-economic-private-read-nil-red.log`. The initial PostgreSQL test used the wrong local constructor name (`NewStore` instead of `New`), corrected as a fixture compile error, not counted as a product RED. Full native integration remains unfinished.

Review: no AI canonical world access, no foreign quote, no mutable/RNG probes, ordinary authority shared by controller type, closed body/pin/freshness checks, reserved population and no-repeat restart covered. Remaining limitations include inherited shared arithmetic/scans/terrain order (not a native pipeline or huge-map performance claim), no full native phase/strategy/bounds producer or live controller wiring, and no independent binary/provenance certification (deferred). Do not activate the full retail controller from this intermediate.
