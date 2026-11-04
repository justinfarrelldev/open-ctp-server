# Command-local city influence dependencies

The ordinary mechanics gateway no longer regenerates pinned city influence merely
because a submitted command is spatial, annual, or lifecycle-related. Every known
command uses an exact before/after dependency comparison. Unknown command families
and legacy pins without the territory policy retain the existing full sweep.
Noop retains its existing early return. This is not command authorization.

The snapshot owns scalar city IDs/owners/centers/effective pinned radii; every tile
ID/coordinate/national owner/retained influence assignment; and the complete optional
Grid value. No pointers into mutable trial backing slices, hashing, retained world
cache, new authority, or callbacks are involved. Tile geometry includes legacy
bounds and FIRST/LAST alias effects. Source callbacks may mutate trial geometry:
changes are detected even behind nominally nonspatial command labels. Terrain,
pollution, units, queue data, and population within the same radius bucket are not
inputs to this flood-fill. New flood-fill inputs must be added to this key.

Actual changes still invoke the same complete refresh, including captures, loss,
founding, radius changes and retained-claim changes. Native callbacks and refreshes
inside ordinary bodies are untouched. In particular this does not suppress original
CityData::AdjustSizeIndices city-influence events: CityData.cpp5290–5333 emits them
when size changes OR the index is zero. The modern outer sweep is not that event.
National-border generation on founding/capture remains unchanged. Movement-order
pruning remains unconditional; final admission, rollback, RNG, replay, receipts,
fog processing, viewer isolation and outbox recovery remain unchanged.

A valid sparse retained assignment is history, not a request to repair the map.
Queue edits and cancelling a terrain job must not fill unrelated influence cells.
Actual ordinary-body runtime REDs demonstrated both unwanted repairs before the
new gateway condition. A second runtime RED exposed missing geometry/topology/
claim inputs in the earlier WIP key; the complete owned key fixes that Go defect.
Neither finding is an original CTP2 bug or a new AI-flaw count.

## Verification

Isolated parent29e671cb:1100 engine tests/1831 named normal passes;92 relevant
engine tests/130 named actual-race passes with exact inventories.690 consumer and
freeze normal/668 consumer actual-race/9 actual TEMP-SQL original-CAS, rollback,
restart, receipt, replay, army-order and foreign-canary races PASS/no SKIP. Vet/build
pass. The same two known fullgame failure bodies persist; diplomatic row2 passes.
Those failures, broader-root diplomatic failure and full AI parity are not waived.

CPU-only9800-tile boundary, three single-call samples:1 city full sweep0.624–0.644ms
vs complete snapshot+comparison0.212–0.470ms;32 cities1.017–1.092ms vs0.274–0.342ms.
The exact proof costs more transient memory:~631/633KB in two allocations vs
~464/542KB in28–34/395–405 allocations. The key dies at the command boundary.
Legacy pins keep their cheaper old sweep rather than allocating this key. These
are not complete request, SQL, native annual, terminal-game or whole-turn results.

Evidence: `/tmp/ctp-ai-parity-recovery/influence-commit-*` and the earlier
`influence-geometry-runtime-red.log` / `influence-world-label-runtime-red.log`.
