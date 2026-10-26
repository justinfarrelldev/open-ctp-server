# World wrapping

## Server implementation

- [x] Verify original shape definitions: Earth XWrap yes/YWrap no; donut both yes; flat neither. Original shape screen disables flat; support it safely rather than reproducing that UI bug. Earth is topology, not geography.
- [x] RED: shared-topology tests fail on missing implementation; engine tests fail on missing canonical topology; projection test demonstrates false wrap flags; host/create/AI tests fail on missing shape/displacement support.
- [x] GREEN: shared rectangular-coordinate topology with canonical coordinates, shortest signed offsets, deterministic half-axis ties and unique non-self neighbors.
- [x] GREEN: selectable map_shape (earth/donut/flat), Earth default for newly hosted games, persisted game/world configuration and canonical topology. Validate shapes and retain setup/owner authorization.
- [x] GREEN: seam-aware direct/retained movement, disembarkation, routing/heuristic/directional costs, sight/LOS, ZOC, combat/special ranges, settlement eligibility, city/improvement territory, trade distances, rivers and viewer-only AI navigation.
- [x] Preserve existing range metrics and legacy no-topology saves/generator fixtures rather than silently migrating old gameplay.
- [x] Refactor: centralize shortest offsets, remove obsolete bounded production helpers, audit coordinate arithmetic across engine, projection, generation and AI. Fix unequal-axis LOS overshoot.
- [x] Regression tests cover Earth/donut/flat, horizontal/vertical seam movement, manual commands, rejected noncanonical targets, save/reload, LOS/city-radius/rivers, projection routes and host-to-engine handoff; SQL round-trip includes donut shape.
- [x] Audit original MapPoint and shape-screen/profile sources; document the rectangular-coordinate adaptation and original disabled-flat/aspect-ratio omissions.
- [x] Refresh production freeze manifest (including new geometry/migration) without weakening checks; refresh genuinely observed acceptance state/event pins for changed default Earth worlds. Winners/reasons/budgets/restart checks unchanged.
- [x] Update API/Swagger and topology/client contracts, including deployment migration and compatibility warning.
- [x] Full `go test ./...` passes.
- [x] `go vet ./...` and final diff/source review.
- [x] Atomic server commit with unmodified pre-commit hook (`swag init`).

## Client compatibility audit (not implemented in this server change)

- [x] Inspect sibling client: dimensions rejects wrap flags; coordinate admission and camera are bounded. Document exact follow-up in `docs/world-topology.md` and warn that old clients need explicit flat games.
- [ ] Client follow-up: accept wrapped dimensions, submit selected shape, normalize commands/picking, repeat observed terrain/actors/artwork and support continuous camera, seam-aware previews/animation/hit-testing and reconnect.

## Validation notes

Initial full-suite RED exposed expected SQL fixture changes, the production lock, and public-executor artifact drift. Repaired the memory SQL adapter/fixtures, extended the lock inventory by four production paths and updated only observed artifact hashes. Final full-suite GREEN includes original gameplay/world fixtures, onboarding, boundary and public executor/restart scenarios. No pre-commit rules/hooks changed. No client files changed; client rendering is explicitly not claimed complete.
