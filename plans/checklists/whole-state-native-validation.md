# Whole-state native validation

- [x] Confirm hotspots under `ValidateState` in r27: 8.30 s sampled; of 2.38 s in `runtimeRulesForState`, 0.51 s from legacy agreements, 0.40 s from government transitions and 0.12 s from observer lifecycle.
- [x] RED: adding an empty historical observer cohort cost 24 allocations in the complete validator (budget 8).
- [x] GREEN: use the validation call's existing `stateValidationRules` at these lookups, including the journal's reconstructed baseline and directly profiled map, goods, cells, diplomacy and city checks. Standalone wrappers retain independent compilation. The `runtime` argument of the economy validator is **not** proof of a prepared graph. No callback, scheduler, clone, ownership API or validation order changed.
- [x] Check independently compiled graphs, pin/bytes, first errors and nonmutation in the existing validation preparation suite. Added controls for changed journal birth and for foreign runtime capability selection. Substituting a caller's runtime for the private preparation in an overlay made the foreign-government test fail (incorrectly accepted).
- [x] Compare exact errors on six independent mutations of a real snapshot: target government, event actor in LastBegin, legacy roster owner, original baseline birth sequence, journal baseline birth sequence and rules hash. All rejected with identical first errors before/after.
- [x] Run focused race tests and full engine tests with installed retail data. Review diff: only the source of static rules changes; all history and state checks remain. No freeze or commit.

## Captured complete-validator benchmarks

Revision 67 of game 771 from the huge year-two debug run: 9,800 tiles, nine nations, JSON SHA-256 `1326492a1242877ab71e255159a2ab81bab9d0b786d1fff0a1d1d0a7c95c24f2`. Benchmark the **complete** `ValidateState` after typed decoding, not clone, canonical admission or end-to-end turn time. First call in a fresh benchmark process (cold); prevalidate once for the warm measurements. One run per configuration; timings are indicative, not an end-to-end latency claim.

| Mode | ms/op before → after | B/op before → after | allocs/op before → after |
| --- | ---: | ---: | ---: |
| Cold, 1 iteration | 677 → 671 | 235,431,944 → 218,006,504 | 1,029,808 → 962,498 |
| Warm, 8 iterations | 305 → 289 | 91,990,236 → 73,043,866 | 410,888 → 343,444 |

On the smaller revision-39 `gov333` capture (1,352 cells), warm allocation counts also fell: 158,237 → 124,643. First-time compilation is still required. The remaining `OwnNativeParticipantCursor` and scheduler/history costs are not grounds for skipping validation.

To reproduce with a state capture, build `go test -c -o /tmp/validator.test ./internal/gameplay/engine`, then run `CTP_VALIDATION_CAPTURE=/path/to/state.json CTP_VALIDATION_WARM=0 /tmp/validator.test -test.run='^$' -test.bench=BenchmarkCapturedNativeValidateState -test.benchtime=1x -test.cpuprofile=/tmp/cold.pprof`. For warm, use `CTP_VALIDATION_WARM=1`, `8x` and a separate profile. The session's captures, binaries, profiles and differential errors are in `/tmp/ctp-full-validation.NPC2g7`.
