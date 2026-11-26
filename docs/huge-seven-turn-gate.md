# Huge-map AI turn latency gate

From the repository root, point `OPEN_CTP_RETAIL_GAMEDATA` at the installed retail `ctp2_data/default/gamedata` directory (absolute path), then run:

```sh
bash supabase/tests/task2/run_isolated_postgres.sh --huge-seven
```

This is an opt-in **acceptance test**, not a benchmark that passes regardless of latency. It creates an empty disposable PostgreSQL 16 database in Docker, applies the repository migrations, starts a real HTTP game, and plays three successive seeded turns with seven country AIs, the neutral actor and one human on 9,800 cells. Default settings: `GOMAXPROCS=2`, `GOMEMLIMIT=2500MiB`, `source-v1`. The harness removes its container and does not connect to the application database. Running `go test ./...` without the disposable port skips this integration test; a skip is not a latency pass.

Each measurement starts immediately before the human's HTTP pass and stops after the real synchronous worker returns. The test then verifies the human is active and selected, the game did not end, all nonhuman accounts contributed committed receipts, and the canonical state, city count, revision and receipt count match the reference. **Every round must take less than 500 ms.** A slow but correct round fails and the test proceeds to measure the others. Timings do not include startup, the verification queries, asynchronous queue wait, SSE delivery or client rendering. Consecutive years are different workloads, not repeated samples of one state.

To capture the three worker CPU profiles separately, set `CTP_HUGE_SEVEN_PROFILE_DIR` to a new, empty absolute directory. Inspect one with `go tool pprof -top -cum "$CTP_HUGE_SEVEN_PROFILE_DIR/round-3.pprof"`. Profiling has overhead; use an unprofiled run to judge latency.

Profiling evidence and outstanding work: [Huge-map checklist](../plans/checklists/huge-seven-turn-latency.md).
