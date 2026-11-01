# Current owner source city metrics (partial production capability)

Explicit optional `RuntimeRules.NativeStrategicCityMetricsVersion =
ctp2-source-own-strategic-city-metrics-v1` requires actual native economy V2 and
its ordinary city pipeline. No default/import/old rules pin activates it. The
new owner-only `Projection.NativeStrategicCityMetrics` uses the SAME prepared
Inspector as the ordinary view. It returns the complete real source-owned city
array in its actual order, independently owned pointer values and current
actor/game/rules/catalog/revision/sequence/turn bindings. Per-city CacheTurn is
the actual retained callback year, NOT rewritten to the observation year.

`Inspector.OwnNativeStrategicCityMetrics(ctx, actor)` and its closed typed DTO
preserve independent unavailable versus known zero. Genuine complete empty
source city order is `Cities:[]`; missing source authority is unavailable/error,
never an ID-sorted census. Unknown/unlisted viewers receive no own data, without
breaking their public projection. Foreign visible/fog cities never receive
private source metrics. `ValidateNativeStrategicCityMetrics` checks structural
transport bounds, NOT historical authority or permission. The locked source
factory must still derive input from the same canonical state, after original CAS.

## Audited source and independent knownness (initial checkpoint)

- `citydata.h334`, `430`, `857`: gross production, gross gold and growth are
  actual retained integer getters, not net Yield or an economic forecast.
- `CityData.cpp4399`: happiness is the retained raw DOUBLE.
- `CityData.cpp5118–5168`: GetValue sums nonobsolete local wonder costs,
  effective building costs, m_shields_this_turn, m_trade and route gold. It is
  not gross production, stored shields/food, a future forecast or net treasury.
- `ComputeGrossProduction1180–1243`: actual BIO infection is applied after
  laborers and BEFORE crime/franchise losses. The existing earlier cache lacks
  genuine infection admission, so the new producer deliberately emits nil for
  GrossProduction AND Value. Independent current GrowthRate/GrossGold/Happiness
  remain available from validated evaluated source caches.

This initial temporary partial knownness was APPROVED, not permanent unsupported closure.
The continuation below replaces its always-unknown production/value limitation
only for genuinely certified source prepasses.
It cannot complete city-sensitive all40 goal production. The source infection
owner must supply genuine ProductionKnown from the actual callback; a new marker,
missing counter or retroactive current snapshot cannot certify old production.
The older `OwnNativeCityMetrics` API/formula/omission is unchanged: only common
validated current-cache admission is factored once. New source metrics never
reprocess resources using current crime/government/terrain to freshen history.

SourceActorCityRoster dependency is exact parent2a49c8d; only its necessary
actor-filtered `nativePipelineCityOrder` function is imported from parentd3d.
No older economy/root/game/service bodies are replaced. Normal queue/lifecycle/
army/transit/current-effect/fuel/SourceFrame/probe-denial hooks remain intact.

The observer strategic frame admits the exact current complete owner DTO and
retains missing Value/Production without net-yield substitutions. Partial metrics
do NOT mark whole native economy/map analysis or source policy complete. Current
history/callback/root/reservation/task-body authentication remains separate.

## Genuine source production knownness (continuation)

The shared infection/prepass dependency now retains `ProductionKnown` only after
an actual city-year production callback. This getter exposes GrossProduction and
Value only when that marker AND the genuine infection profile are present. Value
reuses `Inspector.OwnNativeCityMetrics` and its SAME prepared current source asset
calculation; there is no duplicate forecast or city cache. Older numeric caches,
missing profiles and queries cannot manufacture the marker. Independent growth,
gold and happiness remain available, and older CacheTurn remains legitimate.

`TestNativeStrategicCityProductionBecomesKnownOnlyFromActualSourcePrepass` runs
the real constructor sentinel and actual city-year prepass: production12 becomes
known, the shared Value agrees, later logical years do not retime/recompute the
cache, and missing certification leaves production/value unknown. The first
unselected installation run SKIPPED (not RED); selected source run reproduced
actual permanent-unknown runtime RED then GREEN. Logs are persistent at
`recovery/strategic/logs/native-strategic-production-selected-{red,green}.log`.
This closes this getter's temporary always-unknown limitation, not all40 dynamic
producers, source body/history authentication, full controller or native games.

## TDD and test evidence

Missing API REDs: `/tmp/ctp-strategic-city-metrics-{api-red,view-api-red,
view-profile-red,ai-api-red}.log`. Exact source-array API compile dependency is
not an original defect. Actual runtime RED: unlisted selected-profile viewer
lost its otherwise-supported public projection; the own getter now omits data
for that unknown actor (`...unlisted-runtime-red.log`). No foreign read added.

Source-engine actual ordinary callback tests retain growth/gold/HH despite later
source turn/current Yield/government changes, with true CacheTurn provenance,
independent missing production/value, known zero and owned pointers. Actual
TEMP-only PostgreSQL32794/MaxOpenConns1 JSONB restart preserves those values.
Closed null/duplicate/case-alias/unknown/missing/scalar/ref bounds, context and
legacy omission tests pass. Parent source city-order tests prove real append
versus canonical sorting. Projection privacy tests use a labelled synthetic
retained-cache boundary model (NOT a fabricated actual callback trace); foreign
private changes leave own bytes identical. Actor/pin/current-frame/cohort
substitutions are rejected by the observer adapter.

Final exact-index selected full/race/vet/normal-hook gates are recorded with the
commit. Both shared freeze originals are preserved, not shipped/regenerated
permanently by this lane. Full all40/all45/genericV2/source callbacks/historical
roots/native games/whole-turn9800 acceptance remains REQUIRED and UNCLAIMED.

Exact staged INDEX snapshot passed selected `go test ./... -count=1`, six
full affected actual-TEMP-PG `-race` packages and `go vet ./...`; temporary exact417
inventory/count only in the snapshot. Logs
`/tmp/ctp-strategic-city-metrics-index-{all,race,vet}.log`, all exit0. Actual
shared freeze originals remain byte-identical. Existing fullgames are regression
ONLY, not native-controller/all40/all45/full-game or whole-turn9800 acceptance.

Continuation's exact staged-index snapshot passed selected `go test ./...`, six
full affected actual-TEMP-PG `-race` suites and `go vet ./...` (temporary497 only).
Persistent `logs/strategic-production-{all,race,vet}.log` / matching exit files
are all0; BOTH real freeze originals unchanged. Normal hook remains required.

Parent integration preserves the newer source clocks, exact HP/status, material/Gold, infection and independent diplomatic-genesis projections. Full selected repository tests with actual TEMP PostgreSQL, six full affected race suites, vet and exact497-entry freeze pass. Persistent logs: `/home/justi/Projects/ctp-ai-parity-recovery/native-metrics-parent-{focused,all,race,vet}.log`. This is owner-getter/production-knownness evidence, not completed source callbacks, all goals/bodies, native games or performance acceptance.
