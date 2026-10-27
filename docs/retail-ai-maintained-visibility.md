# Maintained authoritative sight

`engine.MovementSight` now uses indexed geometry, shared source footprints and per-viewer reference arrays. `visibility.Project` asks only for the requested roster member's sight rather than constructing every empire's view. Full fog maintenance still covers all empires at the existing pre/post observation boundaries.

## Rules and authority

Reference: `ctp2/ctp2_source_code/ctp2_code/gs/gameobj/Vision.cpp`, especially `DoFillCircleOp`, and `Vision.h`'s explored/reference masks. The port follows the original overlapping-source count model, **not** a silent geometry/range migration: pinned rectangular Manhattan range, wrapped deltas, legacy bounded maps, current forest LOS, source ownership, city/overlay range and wonder radar retain existing server semantics. Native skew MapPoint circle rasterization is not claimed.

- Per-cell uint64 counts retain all surviving overlapping sources. Identical origin/radius sources share a footprint but retain multiplicity.
- Movement, removal, capture and range changes add/subtract only changed source contributions. Source ownership, overlays/effect completion and global radar are read from each current state.
- Geometry/LOS changes rebuild from exact immutable inputs; warm reuse verifies every relevant current input rather than trusting game IDs, revisions or hashes. Legacy first-ID/first-coordinate behavior is preserved.
- Only current visibility is cached. Canonical fog/last-seen memory remains durable and authoritative; no hidden object updates remembered observations merely because a cache was rebuilt.
- Stealth/detection, visible-unit filtering, projections and command authorization remain separate existing gates. Canonical-side spatial indexes never become controller inputs.
- View/footprint/world caches are bounded, independently locked, owned and disposable. Caller maps are fresh; eviction, restart or an out-of-order old read can change cost but not results. Unusually large layouts bypass retention.
- Extreme unrepresentable legacy displacements fail closed; huge radii never drive an unbounded radius-squared enumeration. This safety case is outside meaningful old overflowing range arithmetic and is documented in the flaw audit.

## Test-first evidence

New tracker/lifecycle/source-oracle tests preceded implementation and produced missing-API compile RED (`/tmp/ctp-retail-ai-sight-red.log`). The frozen scanner is the previous **server compatibility** oracle, not a retail-game oracle. Tests compare exact cell sets through movement, range changes, overlap/death, capture, improvement/terraform changes, radar creation/destruction, empty/missing origins, legacy duplicates, every supported map shape, old/new revisions, independent rebuild, eviction and concurrent viewers. Additional cases cover hidden foreign/terrain changes, 40,000 overlapping sources, tiny wrapped grids, output ownership, extreme coordinates/radii and the unlisted-viewer roster gate.

Review found the initial warm read rebuilt its whole terrain signature/map. A 256-KiB warm-read allocation budget failed at roughly 760 kB/read before exact-input cache verification removed that reconstruction (`/tmp/ctp-retail-ai-sight-allocation-red.log`). This is genuine runtime RED; already-passing authority/compatibility invariants were not deliberately broken.

## Offline benchmark

AMD Ryzen 7 7840HS, Go linux/amd64, three 250-ms benchmark runs, 9,800 legacy-grid plains cells and 100 distinct owned radius-two sight sources:

| Sight calculation | Median time/read | Approx. allocated/read |
|---|---:|---:|
| Frozen previous scanner | 49.46 ms | 96.6 kB |
| Maintained warm read | 0.755 ms | 104.8 kB |

This is approximately 65x lower CPU time for this synthetic warm sight query, **not** production medians, peak memory, cold builds, full turns or proof of full retail AI parity. Fresh ownership-safe output is included. Warm allocation is slightly higher than the previous scanner, not lower. Results: `/tmp/ctp-retail-ai-sight-bench.log`.

The controller still uses its old heuristic decisions. Observer-relative retail analysis and the full policy/versioned-memory integration remain open in [the rewrite checklist](../plans/checklists/retail-ai-rewrite.md).
