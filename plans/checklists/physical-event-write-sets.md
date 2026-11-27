# Private physical event write sets

- [x] Instrument `copyOwnedStateFields` stacks and physical dispatcher callbacks on a fresh PG16 restore of Huge revision 97. Historical scoped-successor results (55 world copies) are not today's baseline (52).
- [x] Red: missing fixed-point comparison and fork, then missing vision projection. Rebound-header regression reproduced on the first implementation (same scheduler, different turn). Green: a receipt binds the producer's published turn, then the exact entered turn; it lives only inside this dispatcher loop.
- [x] Fork the **actual mutable region**. Vision owns units, cities and the non-scheduler turn; entrench/empty army execution own units, armies and the non-scheduler turn. Both copy the trace separately. Compare the complement of this same field projection against the real cold codec input/output (including nil, empty, private codec fields and float bits). Share only the private producer's world, never caller ingress. No cached admission, event result, borrowed poll or cross-command receipt.
- [x] Preserve the scheduler's **two** images. Prove the writer reproduces its prior input, and that reapplying the writer keeps it there. Return the actual codec output on a fork and restore the actual writer output on writer boundaries. Run normal codecs on all dirty fields and fall back to the handler's original path on mismatch/error. Vision's later entries inside the existing run retain their historical codec semantics.
- [x] Review producers/consumers against CTP2 `Player.cpp` (UnitBeginTurnVision), `ArmyData.cpp` (AfterCurrent EntrenchUnit insertion), `armyevent.cpp` and `unitevent.cpp` (order, unit, BeginTurnExecute). No policy/GEV/Director ordering changes. Keep governor, MoveUnits/ruins, nonempty improvement pools, unmatched successors and unproved worlds cold. Active nuclear scopes remain cold; entrench/execute detach the active move recorder with its original scope, while active recorder vision still takes its previous path.
- [x] Exercise the captured move command's actual EntrenchOrder and child against the full guarded trial, including active recorder and generation exhaustion at child completion. Check that the previous order and child entry survive, no unit or army write leaks, and only the hot path keeps tile/nation/scheduler storage. Compare scoped vision vs cold in plan, execute, broken second vision subject and a borrowed canceling poll.

## PG97 → 101

Test-only Go overlays log actual full-world copy stacks. Evidence directory: `$GIT_COMMON_DIR/verification/huge-seven/physical-write-set-97/` (restore/probe, count.py, profiles via each log's evidence path, and the entered-order capture). The map has 9,800 cells. `python3 count.py base.log final.log`:

| Copy boundary | Before | After |
|---|---:|---:|
| Foreign vision run (plan) | 1 | 0 |
| EntrenchOrder + EntrenchUnit (execution) | 2 | 1 |
| BeginTurnExecute (execution) | 1 | 0 |
| All callers at revision 99 | 31 | 28 |
| Four-command drive, all callers | 52 | 49 |

Other revisions unchanged: 97: 8; 98: 4; 100: 8; 101: 1. The three eliminated forks no longer traverse/copy 29,400 stable tile rows, idle nations or scheduler history at those callback boundaries. Not a claim about copies elsewhere in the command. Both restores submitted `set-social-policy`, `set-social-policy`, `move-unit`, `pass`; final rev101 SHA-256 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. Instrumented command elapsed 13.830 s baseline vs 13.304 s in the first combined run and 16.812 s in the final run under concurrent validation. No end-to-end speedup claim. Focused pprof samples for the three physical handlers were 0.22 CPU s baseline and 0.16 CPU s final; sample counts are small.

## Validation setup

Use `CTP_NATIVE_ENTRENCH_ORDER_STATE=$evidence/entered-entrench-order.json` for the captured differential; `capture.sh` captures the actual Current while running the identical restore. The compiled full engine test binary should run from the primary checkout's `internal/gameplay/engine` directory (relative synthetic and retail fixture paths), with `CTP_ORIGINAL_AI_INSTALLATION=$CTPCLIENT/ctp2`, `CTP_NATIVE_GOODY_HUT_STATE=/tmp/ctp303-goody-hut-begin.json` and `CTP_MOVE_ORDER_FRONTIER=$GIT_COMMON_DIR/verification/huge-seven/shared-rules-rounds/after/move-order.json`. Without the latter existing capture `TestCapturedMoveDispatchPrefix` fails from a parent-test skip inside a subtest. No fixture edits. The locked source factory choice, foreign snapshot rejection and TEMP PostgreSQL CAS/rollback/restart/receipt tests ran, not skipped (`locked.log`).

- [x] Final checked code: complete engine binary passed with installed fixtures (`engine-installed.log`); focused race run passed, including captured success/late failure and return to the matching factory (`race-final.log`). Final restore counts, hash and all four bodies verified (`final.log`, `counts.txt`).

## Review regressions

- [x] `TestPhysicalVisionCodecErrorOrder` poisons unit HP decoding and city happiness encoding, separately and together, after certifying an entered vision callback. Both handlers keep the exact entered header and the full pre-call state. With both fields dirty, returning the projection error instead of replaying cold failed: `native exact unit health unavailable` instead of `json: unsupported value: +Inf`.
- [x] `TestPhysicalImprovementsVisionDispatch` runs both FIFO entries through `runInline` with fixture-backed empty improvements and a foreign unit. Removing receipt rebinding made the eligible successor replace the producer's tile; bypassing the fixed-remainder check made the ineligible successor retain it. Both mutants still finished both events and cleared radar, so a final-value assertion alone would miss them.
- [x] Restored all three mutations. Focused race suite passed from the primary engine fixture directory, including vision, improvements and captured army successors. No production changes.
