# Observer-relative retail map analysis

This work is in progress. The live heuristic controller is unchanged; influence grids alone are **not** a complete observer model, settlement evaluator or retail decision policy.

## Integer influence grid

Source: released `ai/mapanalysis/mapgrid.h:MapGrid<sint32>::AddValue/Relax` and `mapanalysis.cpp:BeginTurn`. The grid consumes explicit nonnegative observed seeds and immutable **public** geometry. It has no canonical world, terrain, visibility, foreign census, IO or RNG handle. A future producer must supply only authorized observations, preserve missing intelligence and exclude unseen foreign cargo/actual health. The grid envelope cannot prove that a producer behaves correctly.

The active source stencil takes the maximum of all eight adjacent cells, multiplies by double `0.41`, truncates to integer, multiplies by the float32 coefficient and truncates again. All eight directions intentionally keep the active source weight, despite the unused shared-side constant. At the standard coefficient 0.8, seed29 propagates8, not9 from multiplying a combined weight. Seed12787515 gives intermediate5242881 then4194305; keeping the second product in double until conversion would incorrectly give4194304.

The source contribution total/count/minimum/maximum describe admitted seeds, not the expanded influence sum after relaxation. Cell maxima remain unchanged under nonnegative attenuation <=1, because each cell retains its old value. Multiple seeds in a cell sum before relaxation. Source sint32 cell overflow is rejected, not wrapped. Exact totals use wider integers.

AI-016 corrections:

- Checked positive dimensions/resolution, ceil cell counts with no phantom padding; resolution larger than the map still yields a valid cell.
- Wrapping follows the public pinned axes. Flat/earth maps do not silently become a torus.
- Existing server rectangular storage remains unchanged; this API does not perform native skew rc2xy conversion or claim native-coordinate migration.
- Independently owned per-call scratch replaces the source global static scratch/destructor lifetime.
- Explicit cell/seed/neighbor-work bounds, cancellation during traversal, and zero-value rejection instead of division/index panics.

Geometry is public; propagation over its coordinates does not reveal unknown terrain or authorize planning through it. Terrain/path accessibility must be checked separately by the viewer-relative navigation producer.

## Evidence

Literal flat/wrapped/diagonal/coarse/small-grid/two-step arithmetic fixtures preceded the API: `/tmp/ctp-retail-ai-analysis-grid-red.log` (missing-API RED). A later genuine runtime RED caught division by zero on a zero-value grid: `/tmp/ctp-retail-ai-analysis-grid-zero-red.log`. Ownership/rebuild/concurrency/cancellation invariants remain covered; already-green review cases are not claimed as failures. GREEN: `/tmp/ctp-retail-ai-analysis-grid-green.log`.

## Threat/value/own-rank/conventional-risk core

`NewObserverAnalysis` now builds immutable per-actor fields from an **explicit observation frame**. It is not connected to a full authorized production snapshot yet. Forces supply admitted attack/ranged strength and asset values, with public-type estimates explicitly labelled. Observed city value/economic metrics can be unknown; unknown is not silently actual zero. Missing own metrics disable own-rank answers; missing own asset values disable complete most-risk/at-risk-value answers. Amounts always describe observed contributions, not an omniscient foreign total.

The core retains released BeginTurn's one 0.8 relaxation, hostile (below-neutral) threat/enemy value, allied power/value including self, per-actor maximum sums, own-only risk defense and conventional at-risk value denominator including own armies/cities. Allied membership and neutral-regard tests remain independent predicates, as in Diplomat::TestAlliedRegard versus TestEffectiveRegard. Foreign contributors require contact consistently; even maxima cannot consult uncontacted global forces. Input order is the explicit source/native tie order, not a pointer or implicit ID sort.

AI-001/016 deviations are implemented here: value maxima use value fields instead of threat fields; equal own production/growth/commerce ranks return zero without global-opponent extrema; fractional happiness uses actual extrema rather than integer-truncated bounds; selected-risk results belong to the selected city, not the last loop iteration. Empty/missing risk selections and unknown-value denominators are explicit. Conventional risk uses an optional named opponent, never the source -1 array index; strategic/nuclear risk accounting still needs its separate known-intelligence implementation.

Rank extrema/influence are prepared once, giving O(1) own-city rank queries as in the source's cached extrema. A genuine scaling RED measured 4,093 ns/query for100 cities versus80,002 ns for2,000 (19.55x); preparing ranks removed that per-query city census. This guards against quadratic whole-governor ranking. Fields/ranks/metric pointers own their data; concurrent read/rebuild invariants are tested. Aggregate retained field and relaxation work are bounded across the whole observer, not only per actor.

Missing-API RED: `/tmp/ctp-retail-ai-analysis-red.log`. Genuine review REDs: `/tmp/ctp-retail-ai-analysis-regard-red.log` and `/tmp/ctp-retail-ai-analysis-rank-scaling-red.log`. GREEN/source/ownership/rebuild tests: `/tmp/ctp-retail-ai-analysis-green.log`. Foreign-metric noninterference is a pure-input invariant, not a substitute for the still-missing end-to-end authorized producer audit.

## Viewer-DTO force contributions

`ai.ObserveAnalysisForces` is now a real viewer-data producer. It receives only the existing public visibility projection/rules, never canonical state. Own per-unit contributions use projected attack/ranged/health/firepower and public production cost; visible foreign contributions are explicitly labelled estimates from public type records. Private foreign health/attack/firepower fields are never consumed, even if erroneously filled by a future DTO caller. Undetected units/cargo are absent entirely.

AI-018 uses each cargo unit's own health, not its carrier's. Source nonempty-carrier contribution suppression is retained; observed cargo uses its observed carrier location. Own space units are not inserted into ground fields. Missing own carriers, public type/health, positions, negative/overflowing statistics and unsupported cyclic/nested transport graphs fail closed instead of inventing data or querying hidden canonical objects. This is not a completed nested-transport or full combat-modifier/army producer. Zero omitted firepower uses the same default1 as ordinary server combat, not an AI bonus. Negative legacy origins are normalized with checked public bounds. Per-call collections are bounded; cancellation is honored during index/admission/contribution traversal.

Missing-API RED: `/tmp/ctp-retail-ai-analysis-forces-red.log`; runtime admission RED for unknown public health/numeric inputs: `/tmp/ctp-retail-ai-analysis-forces-admission-red.log`; context API RED: `/tmp/ctp-retail-ai-analysis-forces-cancel-red.log`. GREEN: `/tmp/ctp-retail-ai-analysis-forces-green.log`. Additional review feeds the real visibility projector into this producer and mutates private live enemy health/attack and an undetected army; produced estimates remain identical. That scoped noninterference test does not establish a full controller's privacy.

## Observed trade risk and piracy

The observer frame now admits optional route value/path and separately known piracy. Source BeginTurn/AddPiracyIncome and trade/piracy accessors are implemented: per-cell `int((double(value)/pathLength)*1000)` attribution, truncation on `/1000` reads, unrelaxed trade-risk/loss grids, pirate/victim income and value-grid credits. Value10 over3 cells contributes3333 per cell and total9 after source truncation, not an invented residual allocation. Piracy credits are admitted before all actor field construction, excluding the AI-019 clear-order loss. Own piracy value participates in the conventional at-risk denominator. Checked source cell ranges and wider totals exclude narrowing/wrap.

AI-004 empty paths and missing paths are explicitly unknown/unusable, never divided into. Amount, path and piracy knowledge are independent: known no-piracy is exactly zero loss even when private route amount is unknown. Numerical partial stats carry knowledge flags; cell/income queries do not misrepresent unavailable information as known zero. Unknown own piracy credits disable complete own-value denominator answers. Total route/path seed work and aggregate observer field storage are bounded; cancellation is checked while traversing paths.

`ai.ObserveAnalysisRoutes` consumes only the normal viewer DTO. It derives ownership from current projected endpoints, preserves the omitted route path as nil, and consumes gold only when an endpoint belongs to the viewer. Even an erroneously filled foreign-only route Gold field is ignored. A pirate location/owner comes only from a projected army and projected tile; otherwise piracy is unknown. Stale/missing endpoints, contradictory army members and out-of-bounds positions fail closed. No canonical route lookup, hidden terrain search or guessed straight path is used.

Missing-API REDs: `/tmp/ctp-retail-ai-analysis-trade-red.log`, `/tmp/ctp-retail-ai-analysis-routes-red.log`. Runtime review REDs: `/tmp/ctp-retail-ai-analysis-trade-known-absence-red.log`, `/tmp/ctp-retail-ai-analysis-routes-private-amount-red.log`, `/tmp/ctp-retail-ai-analysis-trade-truncation-red.log` (validate source cell range after fractional truncation, not before). GREEN: `/tmp/ctp-retail-ai-analysis-{trade,routes}-green.log`. Additional producer-to-core tests verify that known piracy accounting can coexist with unavailable path risk; source-order/rebuild/ownership, cumulative path bounds, cancellation and own-piracy denominator tests remain covered.

## Observed continent and territory geography

`NewObservedGeography` now constructs sparse eight-neighbor land/water components from current authorized cells. Connectivity follows `World::GrowLand/GrowWater` neighbor semantics on the existing rectangular pinned coordinate grid. No canonical continent ID, hidden landmass size or full-map terrain scan is available. Component IDs are observer-local/disposable and deterministic in x/y source scan order, not canonical IDs. Last-seen terrain remains in the surrounding viewer memory but cannot certify a current bridge/coast; this current-connectivity model excludes stale cells.

Known connecting paths prove shared land even on a partly explored component. Distinct components bounded by known coastline prove separation; components bordering unknown cells cannot prove they remain distinct globally. Sizes are observed lower bounds unless fully bounded by known terrain/map edges. `AverageSettledContinentSize` preserves source integer division **per city before sum**, with water cities still in the denominator. Unknown locations/components keep an explicit incomplete result. Query collections, cells, BFS work and constructor cancellation are bounded; zero-value worlds cannot claim known empty geography.

Territory queries follow `Player::GetLandArea -> Cell::PlayerLandArea/SetOwner`: all owned cells count, including water. A full exact count requires current coverage of the whole public map and explicit known ownership. Otherwise counts/percentages are only observed current lower bounds. Nil ownership differs from known unowned empty ID. Wider integer counts avoid source sint16 summary narrowing. Ownership pointers and input arrays are independently owned.

`ai.ObserveAnalysisGeography` uses only projected terrain and public movement-domain records. Missing or ambiguous land/sea classifications remain explicitly unclassified; no canonical fallback is allowed. Negative legacy origins normalize against public bounds, while stale markers survive into the connectivity admission. This is base-terrain observer connectivity, **not** the complete native coastal-port/canal/tunnel dual-connectivity model; those public effect producers are unfinished.

Missing-API REDs: `/tmp/ctp-retail-ai-analysis-geography-red.log`, `/tmp/ctp-retail-ai-analysis-geography-producer-red.log`, `/tmp/ctp-retail-ai-analysis-territory-red.log`. Runtime zero-value-certainty RED: `/tmp/ctp-retail-ai-analysis-geography-zero-red.log`. GREEN/core/producer checks: `/tmp/ctp-retail-ai-analysis-geography-green.log`. Cases cover unknown versus water gaps, seams, diagonals, stale bridges/owners, insertion-independent components and source averaging rather than a hidden census.

## Safe settlement target selection

`SelectSettlementTargets` implements `SettleMap::GetSettleTargets` ranking/filtering from explicit eligible scored candidates. The producer must still supply observed score, native-order candidate enumeration, public coordinates, observed continent identity and eligibility. Missing score/region stays unavailable. Threshold comparison is strict; water needs the source permission. Stable descending base-score order precedes spacing and separate land/water continent caps25, then the corrected first-kept-continent +2 bonus and final stable descending sort.

AI-020 corrections handle empty/single lists, count the first retained target, and apply the bonus to that actual target rather than an incremented/end iterator. Source tie order is explicit input order. Spacing uses exact squared public shortest-axis displacement with strict `<minimumDistance²`; equality is permitted. Checked coordinates/source sint32 distance bounds avoid overflow.

An exact spatial bucket index replaces the source all-retained-target spacing scan. Integer distance windows split at public wrap seams, including partial final buckets; a naive modulo bucket-neighbor scheme misses some of those cases. Distance comparisons/work and candidate collections are bounded, with independently owned outputs and no global scratch/RNG. Literal source/deviation tests preceded the API (`/tmp/ctp-retail-ai-settlement-selection-red.log`, missing-API RED); GREEN and direct-scanner compatibility/work cases are `/tmp/ctp-retail-ai-settlement-selection-green.log`. The direct scanner is a source-style spacing compatibility reference, not an independent retail execution oracle.

### Versioned static settlement facts

New retail runtime projections pin `ctp2-cell-settlement-score-v1` and include the previously missing terrain city score alongside base/river scores. `RuntimeMovement.CellSettlementScore` ports `Cell::GetScore`: base plus observed city/river coefficients, plus base **again** for an observed good. It does not substitute food/production/gold yields. Source signed32 coefficient/sum bounds, known terrain and explicit configuration/version are required; missing legacy coefficients remain unavailable. Unknown versions, duplicate/missing terrain IDs and unversioned city coefficients fail compilation. Empty catalogs do not advertise this capability.

These optional static fields are omitted from absent/legacy pins, preserving their bytes/hashes and behavior. New imports acquire a new ordinary rules hash; no existing save or AI policy is silently upgraded. Source city-size radii are exposed as independently owned static `RulesProjection.CityTerritory` facts; no private live data is added. The additive viewer fields require no client changes to understand existing commands.

Missing-API RED: `/tmp/ctp-retail-ai-settlement-score-data-red.log`, `/tmp/ctp-retail-ai-settlement-public-data-red.log`. Runtime data-admission RED: `/tmp/ctp-retail-ai-settlement-score-data-admission-red.log`. GREEN: `/tmp/ctp-retail-ai-settlement-score-facts-green.log`. Values in formula fixtures are literal source examples, not independently authenticated retail goldens.

### Safe observed empire bounds

`EmpireBounds` now supplies immutable public-coordinate intervals for the source bounding rectangle role. It preserves half-open extents/zero-radius anchors, performs correct rectangular row-major enumeration, handles empty extents without division, keeps X/Y wrapped centers independent, saturates full axes before multi-wrap expansion and uses checked circular unions. Equal minimal unions retain the existing/history anchor. These explicit safe geometry rules replace AI-021 wrong-axis flags, wrong row stop and undefined Y center rather than copying them as parity requirements. Current rectangular storage remains unchanged, not a native skew migration.

Geometry-compatible unions/expansions own their state; enumeration is cell-bounded and cancellation-aware before/during work. Versioned value checkpoints validate dimensions, canonical full-axis intervals and optional absence before reconstruction. This component does not bind itself to a player/game or prove a full controller history; those belong to the private command-coupled controller context. Actor-event history must use only that actor's own city/army events, never hidden foreign centers.

Literal source/deviation/restart fixtures preceded the API (`/tmp/ctp-retail-ai-empire-bounds-red.log`, missing-API RED); GREEN and direct small-wrapped-interval/minimality/overflow/work review cases are `/tmp/ctp-retail-ai-empire-bounds-green.log`. The independent geometry checks are ordinary Go review invariants, not an independently executed retail AI oracle.

### Observer score footprints and city influence

`EvaluateSettlementCandidates` now scores supplied cells inside an explicit empire area, using the source minimum radius2/squared4 on the existing rectangular metric. Public wrap axes are respected and duplicate physical cells on tiny wrapped maps count once. Complete off-map footprints are rejected rather than admitted by the source upper-border off-by-one. Missing footprint/score information is unavailable, never zero or hidden terrain. Known cell sums are checked against source signed32 range.

Current/last-seen city facts keep their actual center. Geometric exclusions use `2*IntRadius+1`; score penalties within MinSettleDistance halve the original sum once with integer truncation, rather than compounding. Fresh derivation after an observed removal/shrink eliminates obsolete source cache rings. Missing public city radius within its admitted maximum exclusion keeps the candidate uncertain. Last-seen score/city effects carry `BasedOnMemory` through the selected target; current continent connectivity does not certify an old center tile. Candidate/city/footprint work is bounded and cancellation discards partial work.

`ai.ObserveSettlement` supplies these facts from only the ordinary viewer DTO/public versioned coefficients and city-radius policy. Unknown river/good/terrain/radius/legacy score facts remain unknown. It validates matching observed city/tile provenance and coordinates, never reads canonical city growth or private terrain. Integration tests feed actual DTO facts through score generation, footprint/exclusion and the selector with literal source outcomes. These are geometric planning candidates, not authority to found a city or bypass unit/rules gates.

Missing-API REDs: `/tmp/ctp-retail-ai-settlement-scoring-red.log`, `/tmp/ctp-retail-ai-settlement-observation-red.log`. GREEN/pipeline/review cases: `/tmp/ctp-retail-ai-settlement-scoring-green.log`. Clipped-border/tiny-wrap/removed-city changes are explicit AI-020 safety/cache deviations, not independently verified retail behavior.

### Actor-bound settlement observation history and planning

`ai.PlanObservedSettlement` now connects the viewer components to persistent own-observation history and source query cadence. It requires the explicit private controller protocol plus complete versioned public score/radius facts. A game/player/rules/catalog identity and public geometry/origin bind memory. Unsupported legacy context is rejected, not silently upgraded. Own current city create/capture/population/radius/position changes expand historical bounds; removed cities leave historical bounds but disappear from fresh exclusion facts. City bbox radius retains source odd-to-even rounding. Foreign cities never seed/expand own bounds. With no city bounds, the first supplied own ground/non-cargo unit position bootstraps source radius2 once; later movement does not continually recenter it.

The source10-cell search expansion is an ephemeral copy for each query. Stored bounds never expand merely because an action/retry/restart requested targets. Strategy score/spacing/water choices do not rewrite persistent geometry. Exact repeated observation revision is idempotent; changed own city facts within that immutable revision fail. Prior memory arrays are not mutated. Viewer order is explicit for simultaneous initial observations; authoritative native event ordering between collapsed snapshots is **not yet implemented**, so the component is not claimed to reproduce unobserved intermediate growth/capture transitions.

`SettlementMemory` has its own version, source-population limits, strict game/actor/rules/catalog identity, canonical ordered city history and validated bounds. Bounded SHA256/canonical JSON codecs reject foreign identity, future schema, unknown fields, trailing/noncanonical/tampered data and canceled decoding. Digests identify bytes, not permission. This is a component to embed in the complete private controller envelope; it is not itself an atomic command submission or a second mutable authority.

Source/deviation cases fix game44/turn1/current revision, literal synthetic coefficient facts and policy, with exact target IDs/scores, observed growth/capture/army/removal chronology, immutable retry and save/restart equality. Missing-API RED: `/tmp/ctp-retail-ai-settlement-planner-red.log`; source-population runtime RED: `/tmp/ctp-retail-ai-settlement-memory-population-red.log`; GREEN/review: `/tmp/ctp-retail-ai-settlement-planner-green.log`. These are Go source-backed component scenarios, not independent retail traces or complete-game acceptance.

Intermediate actor-event chronology, authoritative site/task eligibility and goal/governor/ordinary-command integration remain unfinished; this read-only planning component does not complete the running settlement controller.

Complete authorized snapshot/city/army-modifier production, strategic-risk accounting, empire summaries, native port/canal/tunnel connectivity, full settlement, path production/trade planning/commands, and policy integration remain unfinished. This is not a complete retail observer-analysis port or live-controller activation.
