# Archived scheduler checkpoints

- [x] Audit rev97 (`huge-seven/established-ai/state97.json`). 49 archived Matching checkpoints = 1,805,128 bytes; 1 archived HumanSort = 255,788; 6 archived move predecessors = 980,143. These **3,041,059 bytes** are 96.1% of archived checkpoint bytes. The remaining 123,369 bytes are paired/no-action evidence; those and standalone sort/coastal/writer buffers retain their existing ownership. The same three shared fields in current receipts total another 3,262,989 bytes.
- [x] Freeze those three fields at construction/decode. Only binary strings are shared; envelopes, mutable siblings and standalone byte outputs still detach. Guard capture and the 8 MiB escaped work limit use the same ordered leaf walk. Neither the guard nor replay cache relies on receipt/digest/pointer identity. No scheduler action, CTP2 `Scheduler::Match_Resources` behavior, persistence version, dispatcher or service change.
- [x] Red → green: first wire/ownership test failed on the missing payload type. Decode same as `[]byte` (including array input and malformed base64); multi-error precedence differential initially failed until the closed matching/sort decoders used real `[]byte` wire fields. Verify cap at exactly 8 MiB and one byte over. Mutate and restore each history path vs the full world snapshot; verify exact shared backing and detached matching records on rev97. Existing scheduler graph differential also compares against full JSON marshal/unmarshal.
- [x] Profile the complete `copyOwnedStateFields`, not just the archive. Medians of 3×40 on the same machine, baseline `0c2610ee` plus identical benchmark: **24,858,429 → 18,468,615 B/op**, 94,459 → 94,058 allocs/op; 49.73 → 39.68 ms/op (noisy). Whole-copy allocation profile: cumulative `copyOwnedSchedulerWork` 1,547 → 743 MiB over the sampled runs. Guard capture + comparison medians (3×8): 32,932,871 → 26,337,272 B/op. No end-to-end latency claim.
- [x] Check warm validator cost rather than shifting copies onto replay reads. An intermediate implementation allocated 10.27 MB/sweep; exact string lookups, including the pruning summary, brought that back to 2.08 MB/6,518 allocs on rev97 (baseline 2.08 MB/6,515). Cold decode still materializes independent input for the decoder, preserving cancellation, byte and identity checks.
- [x] Run engine, retail and replaycache tests with released CTP2 assets; run targeted race checks and captured graph/guard oracles. The MoveOrder prefix suite requires its own frontier, not the rev97 world alone.

Reproduce from repo root (`A=$(git rev-parse --path-format=absolute --git-common-dir)/verification/huge-seven`):

```sh
export GOMAXPROCS=2 CTP_VALIDATION_CAPTURE=$A/established-ai/state97.json
export CTP_SCHEDULER_CAPTURE=$CTP_VALIDATION_CAPTURE CTP_ESTABLISHED_MOVE_CAPTURE=$CTP_VALIDATION_CAPTURE
export CTP_MOVE_ORDER_FRONTIER=$A/shared-rules-rounds/after/move-order.json
export CTP_ORIGINAL_AI_INSTALLATION=$CTPCLIENT/ctp2
O=$A/archived-pass
mkdir -p "$O"
go test ./internal/gameplay/engine -run '^$' -bench '^BenchmarkEstablishedPassWholeCopy$' -benchmem -benchtime=40x -count=3 -cpuprofile="$O/after.cpu" -memprofile="$O/after.mem" -o /tmp/pass-after.test
go tool pprof -top -cum -focus copyOwnedStateFields /tmp/pass-after.test "$O/after.mem"
go test ./internal/gameplay/engine -run 'Test(PassCheckpoint|ArchivedPass|EstablishedPassCheckpoint|EstablishedSingleton|ArchivedHumanSort)' -bench '^Benchmark(CapturedGuardedCheckpoints|CapturedReplayInputScan|OwnedSchedulerGraphCapture)$' -benchmem -benchtime=8x
```

Paired CPU/alloc profiles and benchmark logs: `$A/archived-pass/{before,after}.{cpu,mem,log}`. On the base use only `BenchmarkEstablishedPassWholeCopy` from `pass_checkpoint_test.go`; capture decode and validation run before the benchmark timer.
