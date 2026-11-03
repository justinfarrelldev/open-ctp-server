# Player pathfinding correction

User-requested priority after the bounded request-inspection optimization; do not
wait for the entire AI goal. No subagents.

- [x] Read released Astar::DecayOrtho and server shared routing/planning/execution paths; inspect client coordinate projection. Original skew-map axis discount is not valid for this server's isometric square coordinates.
- [x] RED: literal (-3,0) example plus all-direction symmetry, no zigzag/backtracking on uniform terrain, visible planning/actual retained command, partial movement and exact destination/restart assertions.
- [x] GREEN/refactor: no coordinate-orientation discount in primary route cost; aesthetic preferences must be deterministic secondary ties and cannot make a wandering equal-terrain path cheaper. Preserve AI routing, terrain costs, army/fuel/ZOC/access/visibility and wrap rules.
- [x] Verify player destination orders advance exactly along the chosen legal affordable prefix and retain the original target for later movement; no hidden-cell lookup or unrelated target substitution. Retain explicit-path atomic validation unless requested otherwise by the actual API contract.
- [x] Document the geometry-port defect separately from authentic CTP2 source bugs; do not inflate original defect counts or claim native skew-map parity.
- [x] Thorough code/source/client-geometry review. Working navigation race1.924s/full visibility+HTTP7.097s/1.079s. Isolated committed-baseline-only worktree: ALL1070 engine tests executed in11 bounded normal batches (100each, last70), full visibility/HTTP races5.650s/1.083s, full service normal1.213s, navigation/replay race3.184s, native fuel/movement/range race1.780s; vet and exact unchanged-scope537-file freeze pass. Whole-engine single-command45s timeout is NOT counted as a pass; no tests were excluded from batches. No client/source asset edit or controller activation.
- [x] Publish isolated coherent atomic commit through the unchanged normal pre-commit hook (`swag init` PASS), preserving the unrelated mixed index/worktree. Full AI parity remains open.
