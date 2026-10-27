# Retail AI rewrite: indexed navigation foundation

## Status

**The full retail AI rewrite is not complete.** The existing heuristic controller still selects actions. Retail goals, scheduler, governor/personality/diplomacy, full opportunity actions, versioned persistent AI memory, maintained vision arrays and an independent full-game retail oracle remain open in [the checklist](../plans/checklists/retail-ai-rewrite.md). Do not infer retail decision parity or exhaustive tests from this foundation.

Implemented in `internal/gameplay/visibility/movement_planner.go` and integrated into the existing controller:

- Viewer-only owned navigation snapshots; no canonical state/global world input.
- Indexed eligible cells, cached sorted adjacency per domain and derived per-mover movement legality.
- Reusable node/budget storage, generation-stamped best costs and a deterministic min-priority queue.
- Parent-linked path reconstruction and incremental per-member allowances instead of replaying/scanning the world for every path extension.
- Separate human/robot preferences, target-dependent heuristic and exact existing pinned route ties.
- One prepared context shared across all exploration/embassy destination searches in a planning call.
- Concurrency-safe context reuse; no shared mutable path results, no cross-revision cache.

This follows retail Astar's data-layout architecture but deliberately preserves the current server's adapted geometry and route behavior. It does not silently swap in retail's goal sampler or change AI command budget, RNG, ranking or closeout. Significantly less allocation does not establish whole-game parity.

## Test-first record

Before implementation:

- `TestAIExplorationReusesIndexedNavigation` failed at **3,183,964,320 allocated bytes** for one unit/2,500 cells. Exact candidate assertions already passed; the meaningful failure was the resource bound, not manufactured wrong behavior.
- New prepared-navigation tests failed to compile because `NewMovementPlanner` did not exist. This is **compile-time API RED**, not hundreds of observed independent runtime failures.
- Existing baseline AI/visibility/freeze tests passed and were not intentionally broken.

Tests state their purpose/source in comments and named cases. The initial matrix covers 144 topology/pin/domain/first-move/path-preference combinations with seven targets each. Review adds 48 deterministic weighted-map fixtures with 16 targets and both path preferences, plus direct golden paths, mixed-army/stack/transport/city/ZOC gates, privacy/ownership, concurrent reuse, heap ordering, stamp wrap, legacy coordinate/ID behavior and huge-map allocation bounds. The frozen previous search is an independent **server compatibility** oracle, not a compiled retail-AI oracle. Direct source-supported outcomes supplement it.

GREEN and REFACTOR verification:

```sh
go test ./internal/gameplay/visibility ./internal/gameplay/ai -count=1
GOMAXPROCS=4 go test -timeout=10m -p=2 ./... -count=1
GOMAXPROCS=4 go test -race ./internal/gameplay/ai ./internal/gameplay/visibility ./internal/gameplay/service ./internal/gameplay/events -count=1
go vet ./internal/gameplay/...
go test ./internal/gameplay/visibility -coverprofile=/tmp/retail-ai-navigation.cover -count=1
```

All passed. Coverage of the visibility package is 86.2%; new planner functions are 100% statement covered except `plan` (98.1%). This is not branch exhaustiveness. Freeze inventory is updated from 128 to 129 production files with exact digests; scope/import guards/hooks are unchanged.

Temporary RED/full-suite/race/vet logs: `/tmp/retail-ai-navigation-{integration,api}-red.log`, `/tmp/retail-ai-foundation-{all-tests,race,vet}.log`. These are execution evidence, not a replacement for committed tests.

## Offline scaling

Same synthetic workload as [the investigation](huge-map-turn-latency-investigation.md), one movable unit, all cells currently visible, Go 1.23.0, `GOMAXPROCS=4`, no database/HTTP/live game mutations. Individual before/after samples, **not medians or live round latency**:

| Cells | Before | Prepared navigation | Cumulative allocation before → after |
| ---: | ---: | ---: | ---: |
| 384 | 74.7 ms | 3.27 ms | 75.1 → 1.57 MB |
| 2,500 | 3,941.6 ms | 18.38 ms | 3,186.8 → 10.54 MB |
| 9,800 | 55,832.9 ms | 70.15 ms | 48,720.5 → 44.93 MB |

All returned four candidates. Exact candidate tuples are asserted in the operational regression; route equivalence is tested separately across policy/weighted fixtures. These figures alone do not compare full gameplay/event artifact hashes or prove an entire huge-map turn is 70 ms.

The warm unsuccessful target benchmark reported approximately 1.18 microseconds, 400 bytes and nine allocations per search on this machine. Construction, first-use indexes, JSON decoding, successful-path outputs, authoritative mutations, city calculations, projection and persistence are outside that microbenchmark.

## Retail flaws

[RETAIL_CTP2_AI_FLAWS.md](../RETAIL_CTP2_AI_FLAWS.md) records omniscient global map analysis, the carrier-distance output bug, invalid exhausted/empty research selection and empty trade-path division. It distinguishes enforced current privacy from **planned**, not implemented, mitigations for the unported subsystems. Existing AI-specific difficulty advantages have not been comprehensively removed.
