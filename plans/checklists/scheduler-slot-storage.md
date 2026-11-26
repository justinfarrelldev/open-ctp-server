# Scheduler slot persistence

- [x] Profile established Huge: rev67→76 changed three of 32 slots. Nearly the entire ~15.6 MB `native_source_turn` was scheduler slots. Stage and participant changes are not sufficient dirty signals.
- [x] Red: a single changed slot dirtied the full turn (`TestSchedulerSlotWritesAndReconstruction`); the SQL backfill fixture initially had no `slot:0`. Green: one header (turn minus slots) and exact positional slot rows in the existing manifest representation. Absent, null and empty remain distinct. Sparse changes do not rewrite the manifest.
- [x] Diff immutable encoded slot windows from admitted frontiers. No digest/dirty-bit admission; no planner changes. On ambiguous placeholder, use ordinary full-field encoding and lossless split. Cold reads still enter the ordinary decoder and validator.
- [x] Fresh and upgrade/backfill SQL, canonical and scheduling view equality, slot write invalidation without a revision change, missing-member rejection, rollback/deletion. The PostgreSQL Huge movement regression covers stale CAS, rollback, restart/replay and receipt counts. The storage migration and Go writer must be deployed together.
- [x] Review storage-only boundaries: 32 ordered scheduler slots in the engine; no change to CTP scheduler order, participant selection or mechanics. Only existing state-part rows are used. The transactional token covers their external SQL mutations.

## Measurements

Restored the same seed-991337 Huge PostgreSQL 16 dump at rev67 (9,800 cells). Migrating the existing source turn produced 34 rows (including manifest and header). Independent full DB canonical SHA-256 after backfill: `29389c0666bd0946ed2666685619460035571df38bee37bebb2da0aa4869215c`. Real driver cold `move-unit,pass` reached rev69 `03907cbb52ef1c27a06038320110aad60d3fe0edfd6e9af2ef52aabb015ef598`; warm four commands (two policy, move, pass) reached rev73 `97404eebc824a7e4de90f253911c2d6700ed74a43c0ca1953ac32f4e8067c3cf`. Both results matched the independent raw-split sharded run. Warm final encoding + diff + PostgreSQL patch statement took 172 ms (68 ms diff+patch serialization, 70 ms SQL). Changed native rows were `header` and `slot:8`, not the manifest or the other 31 slots. Cold flush took 2.59 s (122 ms SQL); a warm write under 500 ms does **not** mean a whole turn, restart, or cold transaction under 500 ms.

Isolated paired replay of the recorded rev69→73 transition on two disposable restored databases. Three transactions per representation, independent cold SQL JSONB equality against the real rev73 capture after each patch, rollback back to exact rev69. Times exclude admission, construction of the two indexed worlds, reconstruction for measurement and commit.

| Representation | Diff + patch serialization | SQL patch | Patch bytes | State tuple images written (all sections) | Native tuple image bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| Top-level index, scalar source turn | 316–344 ms | 446–465 ms | 15,265,491 | 84 / 1,014,456 B | 879,065 |
| Admitted slot windows, durable slot rows | 44–46 ms | 58–60 ms | 1,982,999 | 85 / 233,731 B | 2,278 + 96,062 |

Counts use rows with transaction xmin and `pg_column_size`, not WAL bytes. No full-game latency claim. The single-slot row is still sizeable for highly active participants. Cold PostgreSQL key ordering makes semantic whole-row comparisons more costly than exact hot windows.

- Storage oracle: `supabase/tests/task2/run_isolated_postgres.sh` and `--sparse-ai-movement`.
- Go-only replay: set `CTP_BATCH_PATCH_BEFORE` / `CTP_BATCH_PATCH_AFTER` to the captured canonical worlds and run `go test ./internal/gameplay/engine -run '^$' -bench BenchmarkCapturedBatchSectionPatch -benchtime=5x`.
- This run's reproducible DB replay/probe source, captures, CPU profile and paired logs: `/tmp/section-storage-lane/`. Full affected suites with original installation assets: `/tmp/slot-full-retail.log`.
