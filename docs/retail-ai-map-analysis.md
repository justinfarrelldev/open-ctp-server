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

Authorized snapshot production, strength/value/risk/ranks, empire/continent/trade/piracy summaries, settlement, and policy integration remain unfinished. AI-016 also records wrong value-grid extrema and unsafe city-risk returns in the source; implementing the grid does not claim those other paths have been fixed.
