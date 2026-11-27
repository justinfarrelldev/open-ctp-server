# Scheduler work wire limits (execution model 4)

- [x] Red: history differential could not find a measured row; the signed-zero control failed against `reflect.DeepEqual` (`0` and `-0` encode to different lengths). A stable-remainder control and the checked constructor also failed before implementation.
- [x] Check the original raw ingress bound before nested decoders. Then check the decoded object's actual escaped size, including noncanonical ingress such as unescaped `<`. Bound the initial scheduler work template before constructing its independent slot maps. Keep size checks at normalized-copy and ProcessSquad mutation boundaries.
- [x] Retain privately detached current/archived receipts and the checkpoint-stripped live remainder. Compare the complete candidate graph (including nil, slice order, map contents, IEEE signed zero); a miss still runs the ordered encoder. Nothing is keyed solely by a digest, pointer, actor or revision. A measured former current can become the appended history entry. No disk format or CTP2 callback/order change.
- [x] Verify the final direct-mutation, malformed ingress, error order, 8 MiB ±1, PG97 sweep and four-command replay differentials, and the engine suite.

**PG97:** One restored Huge/seven scheduler sweep dropped from 32 residual marshals (2,201,459 bytes **after** the old base64/geometry accounting) to zero. All 50 archived receipts were omitted; the complete escaped-work oracle agreed at exact and one-byte-under limits on every slot. Independent PG16 restore emitted `set-social-policy`, `set-social-policy`, `move-unit`, `pass`, rev101 SHA-256 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. This is removed codec work, not a claim about the whole handoff clock.

Source check: `ctp2/ctp2_source_code/ctp2_code/ai/strategy/scheduler/scheduler.cpp`, `Scheduler::Initialize`, still corresponds to per-goal zero exec/pruned counts, zero agent totals, and cleared matches. The checked template does not share writable maps among slots.

Repeat from the repository root with `A=$(git rev-parse --path-format=absolute --git-common-dir)/verification/huge-seven`. `CTP_VALIDATION_CAPTURE=$A/established-ai/state97.json go test ./internal/gameplay/engine -run 'TestScheduler(HistoryWire|WorkIngress)|TestMeasuredPass' -v`; four-command SQL probe: `bash "$A/closed-current-matching/run.sh"`. Logs: `huge-seven/scheduler-history-wire-bound/` in the common Git verification directory.

Full engine suite passed with the installed release tree available at `ctp2/`, `CTP_ORIGINAL_AI_INSTALLATION=$CTPCLIENT/ctp2`, and `CTP_MOVE_ORDER_FRONTIER=$A/shared-rules-rounds/after/move-order.json`. Engine vet and `git diff --check` passed. The earlier fixtureless full run could not open `DiffDB.txt` or the MoveOrder frontier; it was not counted as a pass.

Review repair (5cb3daf9):
- [x] Reproduce live/restore factory identity and reflective mutation of shared evidence.
- [x] Move measured sizes outside all work/state graphs; bound storage and check values, not identities.
- [x] Check exact bounds/error ordering, race isolation, complete PG97 owned-copy cost, and actual accepting prefix resume.

The previous in-work `HistoryWire` design is superseded. No work, turn, returned State, or cached parsed State carries size metadata. Three process-private size tables hold decodes of **stripped** JSON (matching, HumanSort, remainder); each is limited to 128 entries and 4 MiB of represented compact wire, with short owned keys. Actor/digest keys select candidates only. A hit compares the detached value once; copying the admitted result does not measure or refresh it. Checkpoint and geometry lengths are still computed from the actual candidate. A failed receipt encoding remains in the envelope for normal first-error ordering. This changes no CTP2 mechanic or wire field.

The arbitrary factory observed a shared pointer in two idle constructor slots but not on cold restore before the fix. Clearing all reflectively reachable count maps on a returned work reached the retained snapshot before the fix. Both controls now exercise a real native constructor and decoded-state cache. PG97 exact-bound controls find all 50 archived projections and all 32 remainders in private storage. The actual hint probe is `CTP_NATIVE_BATCH_CAPTURE=$A/established-ai/state97.json bash tools/verification/native-matching-hint.sh` (rev99 accepting prefix resumes once).

Full `cloneOwnedState` benchmark (not just the bound helper): `CTP_VALIDATION_CAPTURE=$A/established-ai/state97.json GOMAXPROCS=2 taskset -c 2,3 go test ./internal/gameplay/engine -run '^$' -bench BenchmarkPG97SchedulerWireOwnedCopy -benchtime=20x`. Alternating pre-repair / repaired binaries on the same checkout, three samples each: **87.45 → 85.68 ms/op** median, **20,545,687 → 20,254,829 B/op**, **112,129 → 99,789 allocs/op**. Timing ranges overlap (82.64–112.75 vs 81.11–107.84 ms); reduced allocations and removal of the repeated comparisons are stronger evidence than noisy wall time.

Repair evidence (red controls against the pre-repair binary, final race, capture controls, positive prefix count, and paired copy benchmarks): `$A/scheduler-history-wire-private/`.
