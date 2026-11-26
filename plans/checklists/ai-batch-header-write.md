# One header write per AI command batch

- [x] Demonstrate redundant writes with the final-only encoder and retained command evidence.
- [x] Compare-and-swap the locked revision and sequence once, requiring contiguous receipt/event/outbox evidence; keep ordinary one-step guards.
- [x] Exercise disposable PostgreSQL, memory store, locked publication and sparse patch paths; record physical write counts.

At `fb8e53f4`, the second append in the two-action mock unexpectedly executed a header UPDATE before inserting its receipt. After the change, only Flush updates the header. The PostgreSQL 16 disposable fixture measured one `pg_stat_xact_user_tables.n_tup_upd` increment for three revisions, including one with no events. The final phase changed; an unrelated tile retained its `ctid`. Corrupted evidence, a stale predecessor, and an ordinary update that tried to consume even valid batch history were rejected.

Receipts, events, exploration and outbox rows are **not** delayed. The next command can read the preceding receipt in the same transaction. A two-command memorysql test combines final-only encoding, post-flush token locking, commit, publication and a fresh locked read. No change to terminal handling, callbacks, game timestamps or CTP2 mechanics.

Validation: `bash supabase/tests/task2/run_isolated_postgres.sh`, `go test -race ./internal/gameplay/store ./internal/e2e/memorysql`, `go test ./internal/gameplay/service -count=1`. This counts header updates only; it does not measure full-turn latency or eliminate evidence writes.
