# Native Cell::m_objects and shared DB insertion

Explicit, **unactivated** `NativeCellObjectsVersion = ctp2-source-cell-objects-v1`
requires the existing complete native PW/connectivity metadata. Old nil is UNKNOWN;
no load, query, completed-overlay scan or preview initializes source history.
This implements a shared source kernel, not full CreateCity/PW/controller completion.

## One authority

`Tile.NativeCellObjects.Objects` is the ONE mixed source-ordered array. Its closed
kinds distinguish actual trade-route pool IDs, actual under-construction terrain
improvement job IDs, and DB record IDs. Installations are a DIFFERENT source pool
and spatial tree, not another kind here. DB names resolve against original ordered
`NativePublicWorks.Records` (array index is source ordinal); its source SHA and the
immutable rules pin bind the table. These bindings are not historical proof.

`NativeCellEnvironment` remains the ONE retained movement authority. Optional raw
Categories and TerrainMoveCost record actual source callbacks. Genuine world
construction creates known-empty objects, category0 and actual base/river cost
BEFORE objects/cities/PW/routes. `InitializeNativeEconomyWorld` uses the same leaf;
standalone `InitializeNativeCellObjects` is an alternative fresh-world constructor,
never an initializer to call again after economy-world construction. The new
selector is not enabled by an importer, game setup or controller default.

## Exact kernel

Source: `gs/world/Cell.cpp:913–951`, `terrainutil.cpp:154–191`.

- `insertNativeCellDBImprovement(ctx,state,runtime,tileID,id)` prepares once; a
  batch uses `prepareNativeCellObjects` and `insertDBImprovement` directly.
- Scan actual mixed objects BACKWARD. For DB entries only, delete when
  `old.Class & new.Excludes != 0`; otherwise SAME ID returns early. There is NO
  additional same-class predicate. Higher-index exclusions already removed survive
  that early return. Other object namespaces/order are untouched.
- If no duplicate return, append DB ID at tail. Road level1..3 rewrites raw road
  and performs actual SetEnv cost/CalcMovementType. OceanRoad performs actual
  SetEnv cost/canal/Land. Invalid road levels preserve the source release guard.
- `bestRoad` uses original row order, SAME current effect resolver, actual OWN
  enabling advances and present MoveCost: lowest cost, LAST EQUAL wins.
  `setCityRoad` inserts directly and legitimately costs no PW/gold for EITHER
  controller. It is not a public skip-cost switch or a fabricated job/overlay.
- Paid PW caller owns normal purchase/progress/frame/admission and the whole
  trial. Actual `TerrImproveData::Complete:78–109` inserts DB, removes its real job,
  creates a distinct installation when applicable, then calls the SAME explicit
  terrain-cost recalculation. These higher-level body joins remain open.

Source `SetEnv:848` invokes CalcTerrainMoveCost; duplicate return does NOT. Actual
source cache may therefore differ from a freshly computed minimum. Ordinary MOVE
and native capital path read the retained cost under this selector. Cost callbacks
use source absolute minima/current effects, not legacy overlay deltas. Unsafe
nonpositive/sint16-overflow costs reject atomically rather than wrapping/clamping.
Native cell food/shields/gold use the actual DB subsequence, not completed overlays.

AI082 current-effect correction remains: stale road identity/raw road cannot grant
Land after a terrain conversion with no applicable current effect. Actual shallow
conversion clears canal but retains DB identities; recalculation cannot resurrect
that canal. A real new self-excluding OceanRoad insertion can set it again, unlike
an unexcluded duplicate's early return.

## Shared callbacks and integration

`Insert/DeleteNativeCellTradeRoute` and `Insert/DeleteNativeCellTerrainImprovement`
are low-level ACTUAL callback leaves on an already-owned ordinary trial. For batches
reuse `nativeCellObjectsContext.mutatePoolObject`, not one world preparation per
path cell. Pool objects must already exist on insertion; removal runs before pool
finalization. Route Add uses IsPresent/no reorder then sets cached Trade; Delete
stable-deletes and clears ONLY after the last actual route. Empty deletion is safe.

IMPORTANT source `World::SetMovementType:421` replaces the ENTIRE movement mask.
`ConvertToShallowWater:271` can therefore clear Trade while retaining route objects.
No validator/query derives a second private Trade bit from membership. Actual
AddTradeRoute or CalcMovementType restores it at the real callback only.

`SourceCellObjects` returns an owned canonical-side read; prepared readers avoid
per-candidate compilation/indexing. Closed codecs reject null/missing/duplicate/
alias/unknown metadata, bad pins/versions/refs, partial grids and borrowed IDs.
Independent repeated-Tiles root protection also covers cell objects without ENV.
Trial clones and public ENV/objects getters own all child arrays/pointers. Context
cancellation and source preflight denial leave state unchanged. No IDs/RNG/work,
extra source event, permission, price or controller-only mechanic is introduced.

## Source-first evidence

Persistent logs: `/home/justi/Projects/ctp-ai-parity-recovery/strategic/logs/`.

- native-cell-kernel-api-red: missing source metadata/kernel API; one wrong fixture
  type spelling is separately corrected, not a runtime defect.
- native-cell-callbacks-api-red, native-cell-cost-api-red, native-cell-getter-api-red:
  missing callback/cache/read APIs, followed by real execution GREEN.
- native-cell-trade-cache-runtime-red: incorrectly imposed route/cache equality
  rejected actual SetMovementType chronology; GREEN retains the one cached mask.
- native-cell-economy-runtime-red: actual free DB road still yielded legacy fake
  overlay999, corrected to shared source DB bonus3 and retained capital cost73.
- native-cell-shared-green, native-cell-admission-green, native-cell-getter-green:
  strict current/restart/clone/cancel/probe/source-order/exclusion/canal tests.

A fixture initially gave the tunnel a self-excluding row while expecting duplicate
return. It was corrected to an unexcluded duplicate; genuine remove+insert is NOT
mislabelled canal resurrection. Review cases already GREEN are not invented REDs.
Full selected/actual-TEMP-PG/index/race/vet results are recorded separately once
run on the EXACT final staged snapshot. Existing fullgames are regression only.

## Still open

Actual installation pool/tree/vision callbacks; parent paid PW body completion;
full private CreateCity population0/Kill/actual global MakePop/SettleBuilding tail
join, new population0 history semantics and both advertisements/Inspector; single
raw MP; genericV2/source-history/original-CAS root; ALL40/45; actual native four-mode
whole games and9800 whole-turn CPU/allocation acceptance. Only external independent
binary/vendor certification is deferred. This kernel does not activate those.

Final consumer review also reproduced/fixed `native-cell-stack-runtime-red`:
SourceCellStackCanEnter stripped genuine cached Trade merely because unrelated
routes existed; actual DB road without a completed overlay was missed. Under the
new selector it now consumes the ONE retained ENV and actual current DB/category
permission. Old selector behavior is unchanged. Selected source fresh world +
actual ADVANCE_TRADE -> TILEIMP_ROAD Level1/absolute33/free insertion/canonical
restart passes (`native-cell-selected-source.log`), not a full CreateCity test.

## Direct parent recovery validation

The exact staged kernel was recovered without importing the strategic lane's separate unstaged founding/installation/planner work. Parent API compile RED (`cell-kernel-parent-api-red.log`) precedes focused GREEN. Current movement/source-event/health and all parent envelope guards were merged additively. Full selected repository tests with actual TEMP PostgreSQL, seven full affected race suites, vet and exact506-entry freeze pass (`/home/justi/Projects/ctp-ai-parity-recovery/cell-kernel-parent-{focused,all,race,vet}.log`). The preserved worker worktree/index are unchanged.

Parent source review checked `Cell.cpp:848–951` directly: cache-cost update is separate from movement-mask recomputation, and duplicate return preserves higher-index exclusions already performed. The kernel does not yet implement the original `SetCapitolDistanceDirtyFlags(0xffffffff)` consequence of an actual changed cached cost; retained capital-distance dirty/history joins remain explicitly open together with installation creation and the full paid PW/CreateCity bodies. The currently integrated native capital path reads the retained cell cost, but this is not claimed as complete original capital-cache invalidation.
