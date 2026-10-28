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

Complete authorized snapshot/city/army-modifier production, strategic-risk accounting, empire/continent/trade/piracy summaries, settlement, and policy integration remain unfinished. This is not a complete retail observer-analysis port or live-controller activation.
