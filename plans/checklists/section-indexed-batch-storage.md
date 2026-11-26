- [x] Inspect Huge captured section sizes and sparse movement physical writes. Revision 76's native source turn, terrain and rules dominate the 24 MB document; revision-only dirty flags would be unsound.
- [x] Differential tests against ordinary admission, canonical encoding and cold storage splitting.
- [x] Carry immutable section encodings through the locked batch and publish only on commit.
- [x] Measure Huge write timings, external SQL invalidation, rollback and independent reconstruction on PostgreSQL.

No command intent, digest, or cache hit grants permission. Prepare still validates the post-visibility state, the locked read still cold-decodes the canonical document, and publication follows commit. The index contains the exact per-field encoding with ordinary struct tags, not a re-encoding of normalized read fields. Only changed sections enter row comparison. A same-revision external SQL write changes the transactional token; rollback does not.

`supabase/tests/task2/run_isolated_postgres.sh --sparse-ai-movement`: 70×140, real commands and independent canonical JSONB restart comparison. Final encoding + diff + SQL flush 258 ms cold, 20 ms warm on one run (not full turn latency). Warm 15 part tuple reads, 11 inserts/14 updates/0 deletes, one head, 6,982 bytes sent by flush. `supabase/tests/task2/run_isolated_postgres.sh` covered external writes, rollback, token recreation, missing members and legacy migration.
