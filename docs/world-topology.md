# World shape / wrapping

`map_shape` is a topology setting, independent of terrain, climate and map size:

| Value | East/west (X) | North/south (Y) |
| --- | --- | --- |
| `earth` (new-game default) | wraps | bounded |
| `donut` | wraps | wraps |
| `flat` | bounded | bounded |

**Earth does not select an Earth geography map.**

## Hosting and persistence

Supply `map_shape` in the create-game body, or in `update_style` alongside the
current `style` during setup. Values are normalized to lowercase; unsupported or
explicitly empty values reject. The game owner and setup-only mutation checks
are unchanged. Apply migration `20260811120000_world_map_shape.sql` before using
the new server.

Generation pins the shape in immutable world configuration; canonical gameplay
pins shape and dimensions in `topology`. Reload/reconnect never regenerates or
infers wrapping from explored terrain. Existing canonical saves without topology
stay bounded; the migration labels already-started legacy games flat. Low-level
legacy generation fixtures without shape retain their original deterministic
geography/spawn/river pins. Newly hosted games always supply an explicit shape.

Gameplay projects stable public `world` dimensions, `map_shape`, `wrap_x` and
`wrap_y`, without revealing hidden cells. Commands still use canonical in-bounds
coordinates: crossing west from X=0 targets X=width-1. Negative/off-map command
coordinates are not aliases. Small wrapped dimensions do not create self-steps
or duplicate graph neighbors.

The seam applies to direct and retained movement, disembarkation, A* (including
its admissible heuristic and directional route costs), visibility/LOS, ZOC,
combat and special-action ranges, settlement spacing, city influence/national
borders, improvement borders, river artwork, trade distances and projection-only
AI planning. Existing range metrics are preserved: eight-neighbor movement uses
Chebyshev distance; existing Manhattan range rules use shortest wrapped offsets.

## Original-source definitions

- `ctp2/ctp2_source_code/ctp2_code/ui/interface/spnewgamemapshapescreen.cpp`,
  `spnewgamemapshapescreen_setMapShapeIndex`: Earth sets XWrap only; doughnut
  sets both flags. The released screen disables the flat option; this server
  implements neither-axis wrapping rather than reproducing the disabled case.
- `ctp2/ctp2_source_code/ctp2_code/gs/world/MapPoint.cpp`,
  `GetNeighborPosition` and `NormalizedDistance`: neighbors and distances honor
  the world's wrap flags.
- `ctp2/ctp2_released_game/ctp2_program/ctp/userprofile.txt`: default XWrap=Yes,
  YWrap=No.

This implements those wrapping modes on the server's existing rectangular tile
coordinates. It does not migrate the entire engine to native skew MapPoint
storage, or copy the native vertical-wrap aspect-ratio assertion. A pre-existing
LOS loop that could overshoot unequal axes was fixed rather than preserved.

## Client integration requirement

The current sibling `ctp-client` is **not yet wrapping-capable**. In particular,
`src/gameplay/server/v2.rs::World::dimensions` rejects either true wrap flag,
`runtime/view.rs::Camera::constrain` clamps the camera, and coordinate-command
admission uses bounded differences. A server flag alone cannot fix rendering.
Client follow-up must:

- accept public wrapped extents and send the selected shape when hosting;
- normalize picking and command targets to canonical coordinates;
- render repeated observed map images, including actors, borders, rivers and
  paths, without manufacturing hidden terrain;
- support continuous camera navigation and seam-aware movement previews,
  animation/hit-testing and tile-art neighbor lookup;
- preserve flat-world edge blocking and resync/reconnect behavior.

Until that client integration lands, explicitly select `flat` when hosting with
that client. This server change does not claim to repair client rendering.
