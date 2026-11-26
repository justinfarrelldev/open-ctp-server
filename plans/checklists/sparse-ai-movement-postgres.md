# Locked AI movement persistence on PostgreSQL

- [x] Seed a 70×140 Huge map via the migrated write view. Submit two real AI `move-unit` commands under a game lock per batch; publish only after flush and commit. In the next batch both units reveal new fog and one enters a gold ruin (+225). The fixture selects the actions, not a scheduler.
- [x] Count server tuple operations separately from client wire bytes. The cold load is a positive control. In a temporary regression experiment, an extra server-side `length(gameplay_read_state_parts(44)::text)` on the warm path raised normalized reads from 15 to 9,872 while returning no world bytes; the warm read bound failed. Removed the probe and reran.
- [x] Advance the SQL predecessor after staging real evidence, require a stale flush, roll back and check the original header, world and evidence counts. Retry on the still-valid published frontier. Compare full SQL reconstruction to the service's final document by JSONB equality, including new sight, both positions and ruin reward; open a fresh connection and service for restart replay.

Run `bash supabase/tests/task2/run_isolated_postgres.sh --sparse-ai-movement` (Docker, PostgreSQL 16, existing migrations, throwaway DB). No overrides to game functions, mock patches, or migrations. The Go test skips without the dedicated DSN.

| Two-command batch | Part tuples read | Part inserts / updates / deletes | Header updates | Wire bytes received / sent | Flush bytes sent |
| --- | ---: | ---: | ---: | ---: | ---: |
| Cold | 9,835 | 28 / 6 / 0 | 1 | 733,389 / 48,696 | 10,081 |
| Warm, with ruin | 15 | 11 / 14 / 0 | 1 | 23,759 / 53,150 | 6,982 |

The seed canonical document was 610,551 bytes. Wire counts cover game lock through post-flush token read, including pins, command SQL and evidence, excluding measurement queries and commit. PostgreSQL `pg_stat_xact_user_tables` deltas count sequential tuples read + index heap fetches (not unique rows) and actual DML. The warm batch's 25 new/updated part tuple images totaled 8,225 bytes (`pg_column_size`): two units, one tile, 18 fog rows including manifest, nation, notifications, revision and event sequence. Separate legitimate writes include two each of receipts, events, outbox and AI exploration rows: respective tuple-image byte deltas 10,064 / 736 / 104 / 144. Game timestamps and token updates are not world-part writes.

These are physical SQL operations and network traffic, **not** a synthetic `stateparts.DiffRaw` estimate, page I/O, WAL volume, or proof of whole-turn latency. Tuple-image sizes are PostgreSQL representations, not bytes flushed to disk. Test-only deterministic sequential service fixture, not a native Driver campaign or a simulation of two concurrent lock holders.
