# Authorized strategic producers (lane evidence)

This is a source-backed **partial production bridge**, not activation/full retail AI. Worktree `/tmp/ctp-retail-ai-strategic-producers`, branch `retail-ai-strategic-producers`, base `44206a9`. Shared rules/engine/viewer seams below were individually approved by the supervisor. No actor-state/checkpoint root, service, AI driver, original asset or client edits.

## Implemented production source scope

Parent integration review corrected a Go uncertainty bug before acceptance: an empty detected foreign-unit DTO had been certified as actual maximum threat0. `ObservedThreatEstimate` now carries the authorized observed model sum (including literal42), while source `Facts.MaximumThreat` remains unavailable whenever contacted/war opponents can have unobserved forces or contact knowledge is missing. A known-empty complete own contact/war roster independently proves source zero. Source `DEFENSE_NONE` is not selected from absent foreign intelligence. Runtime RED/GREEN: `/tmp/ctp-strategic-integration-uncertainty-{red,green}.log`; initial fixture-only type/field spelling errors were corrected before the actual runtime RED. This is a Go integration defect, NOT an original-source flaw. All broad producer/controller requirements remain open.

- `ObserveStrategicFrame(ctx, ControllerInput, *StrategicDemandCache) (StrategicFrame, error)` consumes the ACTUAL viewer DTO, public roster/type records, pinned owner war roster, own current cities, own retained demand and observed current topology. `DemandBoundary` preserves the actual historical cache provenance alongside converted callback demands. Produces own count/population knowledge, current own nuclear counts, foreign observed/incomplete nuclear counts, base-record force contributions, own city positions/nuclear protection, source per-city-truncated settled-continent average, contact/war observations and sparse sum-of-actor-maxima threat. Native city value/economic metrics stay nil: net `Yield` is **not** the native gross/growth/value getter. Foreign private health/context stats, foreign population/yields/buildings are never used.
- `ComposeObservedStrategicPolicy(ctx, input, program, personalityID, cache) (OriginalStrategicPolicy, complete bool, error)` connects those produced facts to the EXISTING real original strategy callback/composition. Native personality ordinal0 bypasses unused dynamic DTOs, as source does. Missing war roster for non-barbarians returns no policy; other unknown predicates return an explicitly partial policy with `complete=false`. `Facts.Incomplete` also guards consumers using the existing retained-strategy API directly. Analysis completeness is separate from strategic predicate completeness: missing unrelated city economics cannot suppress an independently known strategic branch.
- `CaptureStrategicDemand(ctx, input) (StrategicDemandCache, known bool, error)` loads ONLY the admitted saved owner `GovernorBuildLedger`, never an arbitrary demand argument. All tracked requests must be resolved and histories drained at the saved frontier. Uses ledger-derived accepted-only role debits; retains best-type presence, signed Desired/Maximum for Offense/Defense/Ranged, exact identity/generation/assessment birth/baseline, historical LastRevision/LastTurn and cursor sequence. An ordinary command necessarily leaves saved history one event behind: capture retains that OLD boundary rather than relabelling it current. Later snapshots/events do not recompute source cache. Preferred phase use: capture from `batch.Input()` after admitted outcome replay, then attach cache with the same ordinary command CAS.
- `EncodeStrategicDemand` / `DecodeStrategicDemand` supply bounded canonical SHA256/closed-field identity/chronology codecs. These are component value codecs, **not permission or a second store**. Parent actor-state custody must validate replacement against deterministic capture and retain old cache through the correct native phase; digest alone never proves source authority.
- `ObserveStrategicGeography(ctx, visibility.Projection) (*StrategicGeography, error)` prepares sparse current native components; `Continent` and `AverageSettledContinentSize` query them. Missing profile/current cells remain unknown. Local IDs are disposable, never canonical continent IDs. Unknown frontiers cannot certify component sizes. No hidden terrain enumeration or global continent census.

## Source and literal fixtures

Read-only original root: `/home/justi/Projects/open-ctp-server/ctp2/ctp2_source_code/ctp2_code/`.

1. `ai/diplomacy/sstateevent.cpp`, `ai/CityManagement/governor.cpp:PercentUnbuilt`, `ai/mapanalysis/mapanalysis.cpp:BeginTurn/GetMaxEnemyThreat`: turn76/revision9, no RNG, known no war/no city/no contacts/no own nukes -> literal `DEFENSE_NONE:800`, `EXPLORE_NEAR:1000`, `SETTLE_COMPACT:1100`, compiled spacing5. Actual pinned server projection with owned population1 -> same original composition; unrelated native city metrics stay unknown without poisoning independently known predicates.
2. `ArmyData.cpp:GetArmyStrength:7779+` reads **base record** attack/ranged/firepower plus authorized HP; it does NOT read opponent-sensitive combat-context modifiers. Retained AI-018 correction uses cargo's OWN HP. Literal two hostile units sharing a cell (7 attack*2HP each) plus a second actor at another cell (14) -> source-style OBSERVED MODEL sum of actor maxima `28+14=42`, not max of summed map. It is retained as `ObservedThreatEstimate`, never certified actual maximum foreign threat without complete authorized intelligence. Relax preserves nonnegative accumulated maxima; literal42 also passes the existing actual influence-grid core. Foreign strengths remain labelled estimates. Private foreign Attack/Health and hidden completed tunnel edits cannot alter produced strengths/frame.
3. `gs/world/Cell.cpp:CalcMovementType:786`, `InsertDBImprovement:913+`: source raw terrain MovementType retained; raw Class `OceanRoad` -> CanalTunnel+Land, raw Road level1..3 -> Land, unrelated IDs never classify capabilities. Selected actual `TILEIMP_UNDERSEA_TUNNEL` flags and `TERRAIN_WATER_SHALLOW` Sea|ShallowWater|Air masks are literal opt-in fixtures. Content pin is not vendor certification.
4. `gs/world/WrldCont.cpp:NumberContinents/GrowWater/IsNewWater/ResetCanalsTunnels/GrowLand/GetContinent/FindContinentSize`, `wldgen.cpp:IsNextToWater`: any city next to ACTUAL water is an ocean-flood conduit. Three cells sea/land-city/sea -> same water component size2, not3. Land/sea-tunnel/land -> land component size2; tunnel is restored to water component size1. Five cells water/city/city/city/water must keep oceans separate: middle inland city cannot become a port merely because a prior city was marked a conduit. Stale tunnel cannot certify connection or complete separation. Current rectangular geometry/wrap remains pinned (AI-016), not native skew-coordinate migration.
5. Ordinary paid unitless tunnel command spends2 from3; pending1 is not a bridge; two real ordinary end-turn commands complete it, canonical reload preserves it, and actual visibility DTO -> source geography joins the two land cells without changing tunnel's final water classification. Human/AI ordinary authority is shared. This topology profile does **not** itself grant native tunnel traversal to the shared movement engine.
6. Actual ordinary queue command/private-work CAS -> canonical restart -> exact accepted receipt replay -> ordinary pass/private-work persistence -> canonical restart -> captured Defense5->4 at saved historical frontier. Pending/no replay remains unknown; later unrelated revision/turn/unit changes do not recompute demand. This establishes source capture, not full phase persistence/activation.

## Exact approved shared seams

- `rules.RuntimeRules.NativeConnectivity *RuntimeNativeConnectivity` (nil legacy omitted), `ProjectRetailRuntime` raw profile projection, runtime version/bit/reference-closure admission, owned cloning. Nested objects require explicit false/zero fields; missing/null/duplicate/unknown nested fields reject.
- `rules.PrepareNativeConnectivity`, `.Cell(terrain, completeCompletedImprovementIDs)`, `CloneNativeConnectivity`, `ValidateNativeConnectivity`; optional profile version `ctp2-2003-native-connectivity-v1`. Cell facts certify the FOUR connectivity-significant movement bits from public terrain/completed bridges, not full dynamic GetEnv (e.g. trade-route membership) or command access.
- Canonical `engine.TileOverlay.NativeConnectivity *rules.NativeConnectivityImprovement`: ordinary improvement creation binds it to the pin, canonical validation rejects missing/substituted/unpinned bridge metadata, normalization owns the pointer, completed zero-yield bridges survive the existing persistent-capability filter. Exhaustive reflected field classifier was extended, not weakened. Legacy nil stays omitted.
- `visibility.RulesProjection.NativeConnectivity`, current-only `TileProjection.NativeConnectivity`, `ProjectNativeConnectivity`. Producer uses already-authorized current tile/overlay DTOs, one prepared catalog and sparse traversal; last-seen facts never acquire current bridge data. Unknown overlay identities do not mean no tunnel.
- `retail.ValidateAnalysisGridConfig` replaces validation-only dense allocation in `ObserveAnalysisForces` and `ObserveAnalysisGeography`, preserving exact cell bound/errors. Full influence construction remains separately bounded/dense on explicit request.

## TDD, review and validation

Initial missing-API compile RED (not runtime failures):

- `go test ./internal/gameplay/rules -run TestNativeConnectivity -count=1` -> `/tmp/ctp-strategic-connectivity-red.log`.
- `go test ./internal/gameplay/visibility -run TestNativeConnectivity -count=1` -> `/tmp/ctp-strategic-connectivity-view-red.log`.
- `go test ./internal/gameplay/ai -run TestStrategicNativeGeography -count=1` -> `/tmp/ctp-strategic-geography-red.log`.
- `go test ./internal/gameplay/ai -run TestStrategicFrame -count=1` -> `/tmp/ctp-strategic-frame-red.log`.
- `go test ./internal/gameplay/ai -run TestStrategicDemand -count=1` -> `/tmp/ctp-strategic-demand-red.log`.
- `go test ./internal/gameplay/engine -run TestNativeConnectivity -count=1` -> `/tmp/ctp-strategic-connectivity-engine-red.log`; also had a fixture helper spelling error `copyState`, corrected to existing normalization clone (not mechanics).

Genuine runtime RED:

- `go test ./internal/gameplay/ai -run TestStrategicFrameBarbarian -count=1` -> `/tmp/ctp-strategic-barbarian-runtime-red.log`: wrapper demanded unused dynamic DTOs before the source ordinal0 direct reset; static pinned ordinal bypass fixes this Go boundary error.

- `go test ./internal/gameplay/ai -run 'TestStrategicNativePorts|TestStrategicForceValidation' -count=1` -> `/tmp/ctp-strategic-runtime-red.log`: erroneous cascading port classification; map-area validation allocated24,014,416 bytes versus3,888 on the small map. Fixed actual-water predicate and nonallocating validation, preserving source overlap sums and grid admission.
- `go test ./internal/gameplay/rules -run TestNativeConnectivityRejects -count=1` -> `/tmp/ctp-strategic-connectivity-admission-red.log`: omitted movement field falsely became known0; closed nested decoder fixes it.

Refactor/review: shared validation-only helper; immutable prepared profile index; sparse component traversal and actor seed accumulation; explicit separate analysis/strategic uncertainty; historical demand boundary retained instead of recomputing it. Later source-safety/production/restart invariants were GREEN review additions, not fabricated REDs. Fixture corrections (`sea` versus supported canonical `ocean`, canonical nation sorting versus slice0) were not original/source defects. Initial full affected run failed because worktree lacked ignored original assets; permitted read-only `ctp2` symlink fixed environment, no assets changed.

Validation passed with `CTP_ORIGINAL_AI_INSTALLATION=/home/justi/Projects/ctp-client/ctp2`:

- `go test ./... -count=1` -> `/tmp/ctp-strategic-final-all-green.log` (includes existing whole-game suites; **not** complete new retail-controller acceptance).
- `go test -race ./internal/gameplay/ai ./internal/gameplay/ai/retail ./internal/gameplay/rules ./internal/gameplay/engine ./internal/gameplay/visibility -count=1` -> `/tmp/ctp-strategic-final-race-green.log`.
- `go vet ./...` -> `/tmp/ctp-strategic-final-vet-green.log`.
- Exact lane-local freeze308 validated during full suite, then only shared freeze files restored to HEAD per parent direction; parent must regenerate integrated inventory. Unchanged normal `swag init` hook runs at commit.
- New direct paths do not add SQL/event-family reads; existing database-boundary code remains untouched. No new PostgreSQL boundary is claimed from these pure/viewer/canonical tests.

## Parent integrated validation

Worker commit `2d2a7da53a908de9bfe5cb2339a263e50f9b4d84` reviewed against source and integrated with the uncertainty correction above. Fresh selected-installation/actual PostgreSQL full repository tests, affected AI/retail/rules/engine/visibility race suites, vet and exact312-entry freeze passed: `/tmp/ctp-strategic-integrated-{all,race,vet}.log`. The normal `swag init` hook remains unchanged. Existing fullgame tests are regression gates, NOT new complete retail-controller acceptance. README and current/historical server issue reports were read; no client changes or live game mutations.

## Remaining integration gaps / suggested primary-checklist update

Mark only scoped current DTO/own summaries/base forces/native connectivity/historical demand capture as implemented. Leave full dynamic frame/controller requirement OPEN:

- Native own source city `GetValue` (effective building+wonder production cost + shieldsThisTurn + trade + route gold), gross production, `GetGrowthRate`, gross gold and fractional happiness need a truthful shared numeric profile/producer. Current `Yield`/Forecast is deliberately NOT certified as these getters. No foreign value/economy census or hidden global rank fallback is permitted.
- Numeric directional effective/allied regard and retained border-incursion history need authorized diplomacy/history producers. Actual current own war is independently decisive below-neutral; legacy coarse Regard cannot substitute native numeric predicates. Nonwar contacted contributions are explicitly incomplete, not silently known-neutral.
- Parent owns exact native constructor/early-government-tax-research/map-analysis/new-strategy/readiness/governor phase cadence, retained actor-state demand custody and normal ordinary-command CAS integration. Missing previous cache is never freshly recomputed to choose strategy. Codecs do not grant replacement authority.
- Frame currently uses resolution1 on supported rectangular storage; a different source-selected analysis resolution needs an explicit retained/public configuration binding, not a guessed native resolution.
- Native connected continents are planning facts, not ordinary movement permission: shared tunnel land traversal/path body mechanics are not added here. Cargo/nested/combat-context variants retain existing supported boundaries. Current own-city snapshot order is not certified native risk-target chronology; parent must supply the existing actual native city-order history when invoking order-sensitive consumers.
- No new original AI flaw candidate: port cascade and dense validation allocation were GO port defects; persistent tunnel classification extends SERVER-001. AI-001/016/018/023 exclusions continue. External binary traces/vendor certification remain deferred/unverified.

# Revived scheduler increment (bounded land subphase; no controller switch)

This increment is **not full scheduler/controller completion**. It joins actual
observed settlement producers to durable native goals/owned agents/squads,
`Match_Resources(true)`, real affordable movement/founding bodies and actual owner
history. Missing nonzero source terms defer explicitly. Default strategy's other
native goal types are returned as `UnsupportedGoalIDs`, never silently completed.
Only the parent may finish the overall turn after all remaining families/phases.

## Production seams and exact parent integration

- `CompileSettlementRuntimePolicy(ctx, program, retainedEffectiveStrategy, publicRules)` binds actual source fields, active native land budgets, selected force blocks, distance modifier and pin/catalog hash. It rejects absent native order/force data; only the supported SettleOrder Gold0/Move100 mapping is admitted. Source policy is immutable, not a global registry. `UnsupportedGoals()` owns its result.
- `InitializeSettlementRuntimeHistory(ctx,batch)` requires genuine empty current owned cities and contractv2; it cannot reconstruct nonempty or earlier city order. `DrainSettlementRuntimeHistory` consumes the real actor `CityObservationHistory` pages before generation. Snapshot hydration never replaces intermediate city events.
- Root key `scheduler_runtime`, version `ctp2-observed-land-settlement-scheduler-v1`, owns embedded `GoalMemory`, allocation/execution checkpoint, immutable creation/generation/target/cohort births, historical demand boundary and optional existing nested rally pass. Removed goal IDs cannot be resurrected below the retained sequence highwater. Pass-local completion is distinct from native live-object removal.
- `StepSettlementScheduler` returns one ordinary body or source-pure scoped completion/unknown. `Finished` means ONLY this land matching pass. It emits NO pass/round-complete. `Estimated` and target/foreign-center metadata explicitly label observer-only partial foreign empire bounds (`Complete:false`), not canonical empire centers.
- `PlanSettlementSchedulerCommand` composes real city/rejection history and scheduler pure progress into ONE original work CAS. A nil Command may still return Work; the parent attaches that draft to its next meaningful ordinary action. There is no bookkeeping no-op. For founding, submit the exact returned deterministic actor/task-attempt-scoped `CommandID` unchanged; the native task identity includes actor/game/pass/serial and a failed attempt never reuses its receipt.
- `SettlementSchedulerFromWork(ctx,input,nil)` is a bounded closed canonical STRUCTURAL reader. `ValidateSettlementSchedulerDraft(ctx,before,after)` accepts only same-observation-frame drafts, preserving generation/goal/cohort/center/demand and priority/bid/class/force births, creation counters and tombstones. Execution flags cannot be reenabled within a pass. This is NOT semantic source-outcome certification.
- `PrepareSettlementSchedulerCheckpoint` MUST receive compiled pinned RETAINED policy and reexecutes the actual source step. Pending old bodies keep their birth policy; a completed older turn may begin a genuinely new policy/pass. `PrepareSettlementSchedulerRejectionCheckpoint` likewise requires compiled policy and exact current owner page replay, never a supplied failure enum.
- `SettlementSchedulerResourceKeys` returns `agent:<source-agent-id>` and `unit:<physical-unit-id>` for exact commitments/current bodies plus nested rally aliases. **Parent must put these in the SAME reservation map** as existing transport/refuel/rally/governor task owners, validate ORIGINAL and FINAL headers and invoke the draft helper on changed components. Independent `goal_roster` ownership is rejected, as are overlapping external task units/agents. No shared root/reservation file is edited in this lane.
- **Required before activation:** extend parent's authenticated4196080 history-claim extractor to scheduler founding proofs, nested city-created evidence and `Body.Rejections` pages/failure entries. New typed/digested fields are not independently authenticated historical authority. Program-aware production paths and the parent root/history gates are mandatory; these helpers do not grant a raw opaque-draft bypass.

## Shared ordinary founding evidence (explicitly approved seam)

`rules.RuntimeRules.FoundingHistoryVersion` is an explicit fresh-only immutable
pin (`ctp2-2003-owned-founding-history-v1`), advertised through RulesProjection.
Ordinary retail importing does NOT enable it automatically. Unknown/null versions
reject; absence stays omitted. Existing persisted profile/event bytes are not
migrated. The raw unit-order ability fix separately recognizes native
`Settle:Land/Water` (Mountain/Space alone do not satisfy the released order getter);
unknown extensions leave the profile unavailable. This was a Go producer defect,
not an original AI flaw, and never rewrites old pinned capability bytes.

After actual `foundCity` success, `applyCityCommand` annotates ONLY the matching NEW
own city-created fact with optional closed `AIFoundingEvidence{Version,CommandID,
UnitID}`. No proposal, queued acceptance, capture or missing unit creates this
fact. No extra IDs/RNG/resources or AI-only mechanics are introduced. The trace
and event copies own the optional metadata. Human/legacy event omission stays
unchanged. The existing bounded actor-before-number city SQL carries only this
actor's metadata; source admission checks the exact runtime profile and nested
required/null/unknown/duplicate/version shapes.

Settlement memory retains a task-indexed `FoundingProofs` collection captured
ONLY from exact current immutable pending task/city/tile/unit/command matches in
real owner pages. It does not retain newest-only actor-global results. Proofs
remain through unrelated pages and are discarded only after an actual terminal
source step in the same final ordinary-command CAS. Completion requires that
exact drained post-body proof PLUS current exact owned city/target and original
member consumption. Current own city plus absence alone is UNKNOWN. Exact
ordinary queued failure comes from the existing retained rejection-history family,
not missing receipts or evicted presentation notifications. An independently
satisfied goal may complete in a later native task; that never relabels the
original queued body as successful or prematurely releases its pending resource.

## Literal source acceptance and source review

Source reviewed: `CtpAi::AddSettleTargets`, `CTPGoal::Compute_Raw_Priority`,
`Compute_Matching_Value`, `Execute_Task`/`FollowPathToTask`,
`Scheduler::Match_Resources`, `Cell::GetIsChokePoint`,
`World::Grassfire8/ClipGF/SaveGF`, original unit.cdb/ArmyData order getters, and
ordinary shared `CitySiteAvailable`/founding/queued resolution/event mutation.

- Synthetic source data, turn12/zero AI RNG: raw footprint1300, active base500 and observer center distance6*15=90 -> raw1890, bid1842. First-continent selector bonus+2 is selection-only (1302), NOT GetValue. Candidate pointers/results are owned and cannot contaminate memory, selection or subsequent queries.
- Selected `/home/justi/Projects/ctp-client/ctp2` actual STRATEGY_DEFAULT/GOAL_SETTLE_LAND: Grassland80*13=1040; clipped observed foreign bounds x[6,9), center7; target2 distance5*15=75; priority900000+1040+75=901115; actual100MP settler -> matching901017. Actual isolated body sequence is move, TEST-ONLY parent pass, move, TEST-ONLY parent pass, found, TEST-ONLY parent pass. Every command canonical restarts; stale work and rejected mechanics commit neither work nor RNG. This is not a complete native controller/game trace.
- Real simultaneous AND hybrid queues: accepted founding intent retains original pending body/reservation and is NOT success. Resolution creates exact consumed-unit authority. A genuinely earlier moving different founder uses the SAME task city ID, or original is ordinarily disbanded first: the original body's exact outcome is FAILED from real rejection history, never success from the other city's presence or original absence. Resolver order is actual unit ID then receipt sequence (not guessed submission order). Other newly requested tasks may independently recognize the now-satisfied city goal.
- Actual TEMP-only PostgreSQL32794 tests use real `service.AIGateway.ControllerInput`, actor-filtered city SQL and strict admission into the real runtime: one genuine city and two genuine cities; later ordinary disband requires two owned cities, produces a real spent replacement unit and an actual city-lost fact. Historical empire bounds do not contract. Drain is coupled to a meaningful advertised ordinary fortification, not a bookkeeping pass, and survives JSONB/canonical restart. Only TEMP event/snapshot/state tables are created; no user/game data or original assets change. Engine CAS is tested; this TEMP harness is not a claim to test the entire production SQL submit transaction or whole native game.
- Grassfire literal wrapped7x5 bridge/water output was derived from the released function bodies with a rectangular-neighbor adapter and initialized unsafe locals; no C++ implementation/compiler dependency is retained. Three-cell L corner must yield all false: native first ClipGF loop DOES store -curr, then clears it before ring transitions. The omitted-pass Go port regression was fixed, not attributed to original source. Chokes require complete CURRENT observed native geometry in this version; missing/stale cells never become false.

### Source safety exclusion AI-070

`WrldCont.cpp:Grassfire8` reads `mv` in its initial NW comparison before assigning
WEST; edge paths can also lack a defining predecessor. `ClipGF` initializes
count/going_up only when SE exists, then reads them on other boundary paths.
Distances use sint16 and unbounded propagation may overflow. This version uses
initialized locals and bounded distance saturation; source-defined WEST replacement,
scan/clip/ring order and final boolean union are preserved. Public off-map edges
are not hidden terrain. Parent source review assigned AI-070 to this safety exclusion. It is NOT a claimed original-binary crash; AI-001/016 geometry/privacy exclusions continue.

## TDD and performance evidence (revived increment)

Earlier missing-API REDs: site quotes `/tmp/ctp-scheduler-sites-red.log`, choke
producer `/tmp/ctp-scheduler-choke-red.log`. Additional named missing-API REDs:
`/tmp/ctp-scheduler-draft-red.log`, `/tmp/ctp-scheduler-founding-evidence-red.log`,
`/tmp/ctp-scheduler-founding-admission-red.log`, `/tmp/ctp-scheduler-label-red.log`.
These are distinguished from runtime assertion failures and fixture compile errors.

Genuine runtime RED -> GREEN -> prepared/refactored paths:

- `/tmp/ctp-scheduler-failed-execution-red.log`: unissued FAILED disabled an available army; flags now derive actual issued attempts/current membership and preserve an unattempted available actor.
- `/tmp/ctp-scheduler-clip-native-red.log`: L-corner(2,1) false choke from omitted first remove/clear pass.
- `/tmp/ctp-scheduler-policy-force-red.log`: changed selected Special force ratio shared a policy hash; compiled source forces/all active metadata now bind the snapshot.
- `/tmp/ctp-scheduler-founding-absence-red.log`: actual own city + missing settler wrongly yielded Finished=true without body provenance; now fails closed.
- `/tmp/ctp-scheduler-sparse-baseline-red.log`: three plans allocated227712 vs24242664 bytes merely validating1M public cells; `ObserveSettlement` now shares existing `ValidateAnalysisGridConfig`, retaining exact invalid-dimension/cell-limit errors and cancellation. Final measured224568 vs224360 bytes.
- `/tmp/ctp-scheduler-bid-index-red.log`: ten warm bids allocated59352 vs6422136 bytes for45 vs5000 observed cells. One prepared coordinate/owned-unit snapshot now feeds all bids; final13560 vs13736 bytes (`/tmp/ctp-scheduler-allocation-final.log`). Route/order planners are also reused. These are component allocation tests, NOT whole-turn huge-map acceptance.

Queued source fixtures initially used a later-sorting other-unit ID and therefore
correctly let the original body win; correcting the fixture to the actual
unit-ID/receipt resolver order was NOT a mechanics defect. Engine-only repetition
without a work CAS is not receipt-idempotency authority; that remains the normal
service boundary. Legacy history mock pins do not require executable runtime
compilation; only the explicitly enabled new profile adds that validation.

Final full/race/vet/lane-freeze/hook records appear below. Existing fullgame
suites are regression evidence only, never new ten-subsystem native acceptance.

## Remaining exact scope and server/client issue interactions

- Current v1 has ONE globally active native body; independent multi-agent/goal queued-body fanout is still OPEN. The proof index is per task, but broad all-mode scheduler acceptance requires all immutable outstanding bodies be supplied, retained and reconciled without prune/rollover loss.
- Complete other native goal/target/body families, positive scheduler transport-tail/rendezvous/cargo/group/escort/space/garrison variants, current native own-city asset and directed regard/intelligence producers, source full strategy/phase cadence and partial-map choke knowledge remain OPEN. Existing adapters/kernels do not close these requirements.
- Choke requires full current observed geometry; own cities lacking actual native asset getters or contacted relations lacking native numeric regard defer. No zero coefficients, hidden global centers/ranks, foreign economy or strategic-frame threat-zero fallback are used.
- Parent owns activation, overall phase/end-turn proof, shared root/reservation integration, authenticated history claims, integrated freeze and full seeded-game/whole-turn huge-map/replay/terminal acceptance. The committed earlier `strategic_frame.go` is NOT edited here; parent's threat uncertainty correction remains separate.
- `known-server-issue.md`/both client reports distinguish catalog membership from permission, prospective quote from unit/order permission, queued receipt from mechanical execution, and phase-appropriate pass/round-complete. This code preserves those boundaries: quote only authorized requested current sites using ordinary predicates; revalidate actual advertised founding on arrival; actual post-body history proves consumption; ordinary movement prefixes do not replace shared retained-destination mechanics; only the overall parent ends a turn. Hidden tile/foreign histories remain private. No client, live user data, original asset, canonical-world bypass or credential diagnostics are changed.

## Parent integrated root/resource validation

Parent integration of0ac2c4c adds the SAME scheduler component to original/final batch structural admission, changed-key draft checks and shared `agent:`/`unit:` resource reservations. Genuine runtime REDs demonstrated malformed original scheduler acceptance, raw generation advancement before completion and a scheduler/rally double reservation; all now reject (`/tmp/ctp-scheduler-integrated-batch-{red,green}.log`). These checks preserve source births/headers/resources; they are NOT program-semantic or actual-history authentication. Newly consumed founding/rejection claims still need locked gateway coverage before activation.

Fresh selected-installation full suite, seven-package race, vet, actual disposable PostgreSQL consumers and exact366-file freeze pass (`/tmp/ctp-scheduler-integrated-{focused,all,race,vet}.log`). Unchanged normal hook remains mandatory. Other native goal families/multiple-pending V2/full controller/whole-turn scope remain OPEN; this integration does not silently upgrade the bounded land version.

## Final revived-increment review and validation

Additional source/admission review caught and fixed two genuine runtime REDs:
`/tmp/ctp-scheduler-choke-mask-red.log` (unsupported current movement bits falsely
certified choke knowledge) and `/tmp/ctp-scheduler-space-unknown-red.log`
(unported physical in-space body was labelled ineligible instead of UNKNOWN).
A fixture first omitted required reentry location; that validation failure was
NOT the behavioral RED. Both corrected admission tests are GREEN.

Actual ordinary empty-city capture, after a real declaration of war, now supplies
an additional negative body case: original genuine consumed-unit founding proof
survives the later city-lost event, but current foreign ownership produces a
FAILED objective, not fulfilled live settlement. The first attempted peace move
correctly obstructed; declaring war was a fixture correction, not weakened rules.

Thorough scoped review covered native source chronology/arithmetic/priority,
immutable goal/squad/cohort births and non-reused source IDs, physical prefix and
founding lineage, pending queued bodies, actual retained rejection semantics,
profile/legacy omission, private actor SQL admission, prototype root ownership,
cancellation and per-query preparation. There is **no activation approval**:
parent shared root/authenticated history wiring and all broad remaining scope
listed above are mandatory reviewer/integration gates.

Passed with the selected original installation AND actual TEMP PostgreSQL32794:

- `go test ./... -count=1` -> `/tmp/ctp-scheduler-final-all-green.log`, including exact lane-local freeze324 and existing fullgame regressions. Existing fullgames are NOT new full-native-controller acceptance.
- `go test -race ./internal/gameplay/ai ./internal/gameplay/ai/retail ./internal/gameplay/rules ./internal/gameplay/engine ./internal/gameplay/visibility ./internal/gameplay/service ./internal/gameplay/store -count=1` -> `/tmp/ctp-scheduler-final-race-green.log` (all seven packages pass, including actual database consumers).
- `go vet ./...` -> `/tmp/ctp-scheduler-final-vet-green.log` (no diagnostics).
- Initial full run correctly failed stale frozen hashes inherited from the lane base; no mechanics/test was weakened. Supervisor-approved lane-local regeneration/count324 passed; ONLY `engine-lock.json` and `lock_test.go` are restored to lane HEAD before the final commit. Parent must regenerate the integrated freeze.
- Dependency commits `2f4f919` and `5a86795` ran the unchanged normal `swag init` pre-commit hook. Hook SHA256 remains `22dc9147dcb125790232819e06ea03984cf82b46383e28e531e98b509f12bf55`; final runtime commit passed that same normal hook. No files remain staged; only lane changes are committed.

The TEMP PostgreSQL harness uses engine ordinary-command CAS/restart and real
private read gateways; existing production submit/receipt transactions remain
separate authority. No tests claim whole-controller activation, full ten-system
native games or whole-turn huge-map performance from these component/lifecycle
measurements. Broad scheduler/controller requirements remain unchecked.

## Active generic scheduler continuation: physical queued advertisements

The fresh **explicit** `physical_queue_advertisement_version` value
`ctp2-source-independent-physical-queue-v1` adds independent CURRENT owned
physical cohorts to the queued observer view. Legacy pins remain omitted and
unchanged. This is ordinary human/AI advertisement, not extra engine permission,
source task completion, future MP/capacity, or an AI reservation authority.
The producer filters queue owner **before** payload parsing, closes actual
acting-field schemas (ignored management `unit_id` is not an actor), and unions
current top-army/cargo plus queued grouping/embark references. Every actor and
carrier/army target is filtered, not just a leading actor. Ambiguous/unknown
owned schemas suppress only extra physical advertisements; management timing
remains separate. A shared pure subject-key extractor carries no ownership or
eligibility authority. Actor-filtered queue membership is still not body outcome.

Actual ordinary simultaneous/hybrid queues, both controllers, all six orders of
three independent two-member armies, current cargo, future group aliases, BOTH
embark subjects, foreign-payload noninterference and stale-body rejection pass.
Four affected packages pass full/race/vet. These are component gates, not full
scheduler/all-family/full-turn acceptance. Generic V2 immutable request/cursor
work remains active; missing queue data never retires a body. Fresh exact
per-body owned history and all-family ordinary source execution are required
before generic pending-body retirement/activation.

## Active continuation: exact owned ordinary physical-body journal

`engine.InitializeAIPhysicalBodyHistory` opts a genuine fresh strict419 baseline
into `AIControl.PhysicalBodyHistoryVersion = "ctp2-ai-own-physical-bodies-v1"`.
The control field is omitted for old saves and rejects null/duplicate/unknown
versions. No ordinary import enables it. This is a metadata/history feature,
NOT native order-price/effect parity, controller activation or goal completion.

The existing accepted-event batch receives `PhysicalBodySchema` and
`PhysicalBodies`. A closed typed semantic `CommandPayload` removes ignored
caller fields/private work; raw ordinary event/combat/covert payloads and foreign
rosters are never copied. `EventType` is the actual admitted body event: a real
random failed accepted effect is still an attempted body, not a successful goal.
Call-bound OWN `OwnBefore`/`OwnAfter` unit-reference frames are recorded DURING
actual execution, not reconstructed from later observer snapshots. They describe
references, not inferred affected/consumed objects. `RemovedOwnUnitIDs` is emitted
ONLY from the actual removal mutation; post-frame absence alone proves nothing.
Current physical closure is linear and owner-filtered before copying fields.

Actual late rejected physical bodies add NEW nested
`AIRejectionObservation.PhysicalBodyRequest{Version,Payload}`. Existing scalar
rejected-payload admission is not broadened. The gateway requires the new profile
before exposing this metadata; all nested arrays/pointers/payloads are owned.

Exact adapter seam: `AIGateway.PhysicalBodyObservationHistory` implements
`ai.PhysicalBodyHistorySource`, with distinct page/cursor/entry types.
`Store.AIPhysicalBodyWindow` reuses the same closed actor-filter-before-number,
fixed-frontier, LIMIT+1 bounded SQL. JSONB request ordering/spacing is normalized
semantically; ignored/extra journal fields, missing/null primitive facts, foreign
actors and invalid events reject. Missing receipts still never prove failure.

Actual ordinary sleep/wake/disband, grouping/BOTH transport references, queued
proposal exclusion, actual late rejection, random FAILED accepted attempt,
restart/deep ownership and unchanged ordinary resources/RNG/IDs pass. TEMP-only
PostgreSQL32794 acceptance uses one connection and only three local TEMP tables;
real gateway/history/JSONB continuation preserves old/new bodies and foreign
canary noninterference. Full tests (lane freeze340, then restored exactly), seven
package race, vet and diff checks pass. Strict419 parent extraction does NOT yet
authenticate these new per-task claims: rootV2 birth/cohort CAS binding,
authenticated source claims/replay/retirement and full native-family bodies remain
active requirements, not completion claims.

### Parent integration review: e07c8c3 +3350b6a +7a97768

Parent preserves all independent founding/diplomatic/scalar/rejection traces and the SINGLE AIControl decoder, early V2 reconciliation, actual native genesis/constructor/timer/PW roots and caller-context sale projection. New-family profile checks use the existing SAME-snapshot actorHistoryFamily.authorize hook rather than adding a duplicate parallel authorization mechanism. Physical request subject semantics are shared with queued cohort filtering; exact Body DTO wire naming is corrected by7a97768.

Genuine additional runtime REDs rejected neither negative movement/health in supposed actual unit reference frames nor an unselected management sale in a physical-only queued view. Physical scalar admission now rejects negative references, and extra queued physical advertisements cannot enable city management without its separate selected management profile. Tests `/tmp/ctp-physical-integrated-review-{red,green}.log` and `/tmp/ctp-physical-sale-queued-{runtime-red,green}.log` are GREEN. The first sale test draft named the wrong policy constant; that compile failure was a fixture error, not evidence of a product/source bug.

Fresh focused/full selected-installation and actual TEMP PostgreSQL, six affected full race suites, vet and exact419-file freeze pass (`/tmp/ctp-physical-integrated-{focused,all,race,vet}.log`). Normal unchanged hook retained. These are actual ordinary journal/transport/independent-advertisement gates, NOT native all-order effect/cost completion, canonical physical birth/membership authority, scheduler V2 root proof authentication or whole native controller/game/huge-turn acceptance. Those remain open.
