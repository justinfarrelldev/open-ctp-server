# Participant scheduler Sort publication

- [x] Red: replacement of a Sort checkpoint with identical metadata must not use prior wire; clean accepted receipt shares its encoding through both snapshot copies.
- [x] Green: seal checkpoint bytes at actual Sort writer / decoder. Reuse only complete small receipt header plus the same immutable checkpoint at the locked publication boundary. Unknown and oversized values stay cold.
- [x] Refactor/review canonical bytes, codec error/empty semantics, and detached reads. Measure restored PG16 participant time, changed state-part rows and hashes against parent.

The family is **current BeginScheduler Sort receipts in archived scheduler slots**, not all slot state. The actual sort writer (CTP2 `ctpai.cpp:791`, `scheduler.cpp:550–574`) still computes priorities and rolls back agents. The Go writer seals the replacement checkpoint bytes. An ordinary owned copy shares only that immutable seal, not a mutable history or a slice from the caller. A changed callback/header, changed checkpoint (including a fresh equal decode), absence, or borrowed publication cannot claim a hit. Local and storage empty/null behavior remains distinct. The complete field map has a 4 MiB wire budget per frontier, not a process cache.

The sparse patch verifies the same private field token at the same key and compares the rest of the archive envelope including signed counts. SQL restores have no tokens. Other fields, validation, visibility, command execution, canonical world assembly, and copying the bytes into the SQL shell still cost work. There is no general no-scan/no-copy world claim.

## PG16 Huge/seven, established rev97 → 105

Two consecutive four-command participants in the real batch driver (two sliders, move, pass each). Independent restores of `verification/huge-seven/established-ai/world.dump` under the common git directory; `exact-tile-publication/probe.go`, `postgres:16-alpine`, GOMAXPROCS=2. Installed an AFTER INSERT/UPDATE/DELETE row trigger on `public.gameplay_state_parts` **after restore/migrations**; counted committed operations grouped by actor transaction. Counts exclude initialization and rejected/rolled-back attempts.

| rev | parent inserts / updates / deletes | changed inserts / updates / deletes | scheduler subset (insert/update) | parent actor wall | changed actor wall |
|---|---|---|---|---:|---:|
| 97–101 | 2 / 110 / 0 | 2 / 110 / 0 | 1 / 3 | 13.58 s | 24.27 s |
| 101–105 | 6 / 107 / 0 | 6 / 107 / 0 | 1 / 3 | 6.32 s | 16.89 s |

Total timed actor work **19.90 s vs 41.15 s** (one sample per build on a shared, heavily contended host; no demonstrated elapsed improvement). Before the final indexed-section comparison change, changed actor work measured 16.99 s. The uninstrumented runs above have the same database trigger, without Go reuse counters. A separate logging overlay on that earlier changed build measured **17/24 cold-start and 25/26 warm-start Sort field hits**, skipping re-encoding of 3,333,341 and 4,905,820 binary checkpoint bytes respectively. This is not a count of SQL writes saved.

Restored canonical SHA-256 at rev101 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`, rev105 `7d1d21dfe1f34d68b33a83940701f3555a23a3d560bd5520158d6842bf737179`. All ordered receipt/event/outbox/exploration row hashes matched (105/106/106/15). Probe scripts, trigger, red outputs, retrieval and elapsed logs: `/tmp/sort-pub/{base,run,stats,baseline2,final-pg,hits}`; independent outputs in the directories on line 1 of each log.

## Review rework

- [x] Restore and benchmark the identical-section fast path, retaining envelope reuse on a difference.
- [x] Exercise fresh equal receipt identity, the []byte representation oracle and detached typed API.
- [x] Run the captured round trip and independent sequence isolation under the race detector.

### PatchJSON control (synthetic, not actor wall time)

`BenchmarkSchedulerSortPatchJSON` uses two prebuilt worlds with seven archive slots (128 KiB binary Sort field and 64 detached history rows each). Only the last slot's suffix differs in the changed case. Commands: `GOMAXPROCS=2 go test ./internal/gameplay/stateparts -run '^$' -bench BenchmarkSchedulerSortPatchJSON -benchmem -count=3 -benchtime=300ms`, before and after restoring section equality. Medians of three samples; shared host, not a significance test:

| schedulers | proposed bypass µs / B / allocs per op | restored equality µs / B / allocs per op |
|---|---:|---:|
| identical, shared seal | 177 / 313889 / 38 | 28.6 / 72 / 2 |
| identical, fresh seal | 210 / 313939 / 38 | 29.7 / 72 / 2 |
| changed slot, shared seal | 2430 / 1920739 / 119 | 2627 / 1922180 / 120 |

Unchanged schedulers no longer expand row maps. The changed-slot sample pays for a section comparison and still writes the changed envelope; it does not establish an elapsed improvement for that case. Raw samples: `/tmp/sort-review/{bypass,restored-solo}`.

### Receipt API and controls

**Go source compatibility:** `NativeSourceMatchSort.Checkpoint` used to be a writable `[]byte`. It is now a sealed value; slice literals, indexing and nil comparison on that field no longer compile. Use `receipt.CheckpointBytes()` for a detached slice (including nil vs present-empty), and `receipt.ReplaceCheckpoint(b)` for a detached replacement. Replacement changes identity, not callback metadata or digest. JSON still uses the old slice representation.

`TestSortCheckpointByteOracle` checks direct marshal, strict decode, storage clone and the scheduler owned copy against slice behavior, including null rejection. `TestEqualDecodedSortReceiptsHaveDistinctWriters` fails against an overlaid content-keyed implementation (`fresh decode reused first writer`); equal wire is not evidence of common origin. The same receipt read through the scheduler owned copier retains identity. Red logs: `/tmp/sort-review/{api-red,mutant-red,rows-red}`.

Rev99 capture `/tmp/physical-order-rev99.json`, SHA-256 `00df813becd8fa6c36babecb5d498ba0d0bd906ab065de45dd9eb49ebe361c4d`. With `CTP_VALIDATION_CAPTURE` set, `GOMAXPROCS=2 go test -race ./internal/gameplay/engine -run '^Test(CapturedIndependentSortPublicationBranches|CapturedSortFieldSurvivesParticipantPublication|EqualDecodedSortReceiptsHaveDistinctWriters|SortCheckpointByteOracle)$' -count=1 -parallel=3 -v` passed (50.665s). This includes two separate writer sequences and a parallel owned reader from one published base. One writer installs a fresh, byte-identical valid checkpoint, then edits its local input after preparation. Both prepared branches and the base retain their original bytes. No shared mutable sequence, new PG16 actor measurement, SQL-write savings claim, or full round.
