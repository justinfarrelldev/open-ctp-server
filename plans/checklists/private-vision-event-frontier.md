# Private vision event frontier

- [x] Profile the established year-three command: of 91.32 CPU seconds, `runUnitVisionEvents` accumulated 5.75; 3.85 in turn validation and 1.51 in ownership renewal (pprof `/tmp/ctp470-run.qojq19/cpu.pprof`).
- [x] Red: compare exact mixed-run state and allocation growth against full event trials.
- [x] Retain full validation of every new candidate; reuse admission only while no writes intervene in a private vision run. Do not trust borrowed contexts or factories.
- [x] Measure, run tests and review.

## Boundaries and measurements

- For N contiguous vision callbacks the previous runner validated the complete source turn `4N−2` times (bind and finish; for successors enter before/after). The new private runner validates `2N` times (first bind, every finish and every new entry), plus revalidation if frontier codec normalization changes a candidate. Event ingress checks, bound identity, subject roster and all state-dependent validators still execute. Only the private owned world is reused, never a callback permission across caller code.
- Red allocation comparison on 17 unit events: full 29,845 vs unchanged implementation 29,827. Green: full 29,840 vs private 21,096 (−29%). Tests compare the complete resulting state and retained observation trace. Other tests exercise malformed unrelated history, late generation overflow, mixed city/unit FIFO, borrowed runtime/world/trace mutation and cancellation with rollback.
- The original End handoff accumulated 9.03 CPU s, 7.91 in source-turn validation. Reuse the same freshly opened callback scope on immediate entry to PlayerEnd and RemoveDeadPlayers. No reuse after a write, context check or factory. Red: empty RemoveDeadPlayers path allocated 182 vs 91 required for one binding. Nested city callbacks, actor-end unit/terminal validation, factory boundaries and the full canonical-clone admission remain unchanged.
- Source cross-check: `Player.cpp` in the 2003 source enqueues `GEV_UnitBeginTurnVision`; no source-handler order, arguments, receipt, or policy change intended.

## Final verification

- Restored revision 76 with the main checkout’s `.git/verification/huge-seven/latest-year3/run.sh`. Revision 77 matched the baseline canonical SHA-256 `3e297c996c21e0081c26cc60fe0bf85e2c42730d3bdeda2acc297a144c070e84`. Final profile `/tmp/ctp470-run.tpGUom/cpu.pprof`: vision 5.75 → 2.67 sampled CPU seconds (−54%); turn validation underneath vision 3.85 → 2.35. Actor end 9.03 → 8.60, including 7.91 → 7.51 in turn validation. Host contention differed: total samples 91.32 → 97.73 s, wall 89.5 → 105.1 s. This is a lane improvement, not evidence of lower whole-command latency.
- Focused regression and race tests passed; capture-backed `TestMatchingRunReturnsToFactoryAfterPublication` passed. Full worktree engine test binary passed from the main checkout’s engine directory with `CTP_ORIGINAL_AI_INSTALLATION=$CTPCLIENT/ctp2` and `CTP_NATIVE_GOODY_HUT_STATE=/tmp/ctp303-goody-hut-begin.json`. The initial full-suite attempts without the expected retail fixture path/installation failed for missing or mismatched assets; no test inputs were changed. `git diff --check` clean; no staging or commits.
