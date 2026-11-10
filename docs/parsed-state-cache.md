# Private parsed-state retention

The old exact-byte decoded-state cache normalized/copied a cold row once to retain it, then copied/normalized that retained graph again to return an owned result. The new path parses privately, performs the complete ordinary `cloneOwnedState` validation/copy/normalization, returns that separate owned result and retains ONLY the never-exposed parsed graph. Nothing is retained if parsing, validation, copying or normalization fails.

Warm reads still run `cloneOwnedState` against the exact retained input graph, including fresh full state validation, JSON-semantic ownership and normalization. Parsed storage is not an admitted actor/world/source snapshot, original-work CAS, locked-factory decision or permission token. Apply's separate mandatory post-verifier validation is unchanged. Exact owned byte keys, entry count8, aggregate raw-key budget8MiB, FIFO eviction, cold-miss serialization, concurrent readers and oversized/disabled fallback remain unchanged. No cache graph is returned, including on the first read.

The decoder split extracts the same raw-first source guards and exact typed-decode/error path into `parseCanonicalStateJSON`. Standalone `decodeCanonicalStateJSON` still immediately performs canonicalClone; the private parser alone is not a public admitted-world API.

## Tests and scope

An isolated original-cache runtime RED retains the5% allocation bound: cold415 allocations versus direct277. Current cold is283, avoiding the additional132-allocation graph copy; warm remains132 allocations in the rich-state component. Timing ranges are noisy, and no warm CPU speedup is claimed from these numbers.

A frozen original cache AND original decoder compare first/warm/disabled/over-budget complete states and errors. Actual established native economy and four-mode native participant/source constructors are compared using both ordinary and canonical encodings, with returned rule bytes/player IDs mutated between reads. Existing tests cover corrupt/same-revision edited input, key ownership, eviction, concurrent readers and output ownership. Differential raw-input fuzz ran24,710 working-tree and71,891 exact published-candidate executions in this verification pass. Constructors are not preceding source-year/factory/AI Driver/full-game histories.

Exact565-production Git-blob candidate gates pass:39 focused engine/90 named races,550 AI normal tests,222 visibility/788 named races,49 service history/receipt/replay/SQL/99 named races, full real standard vet/build and freeze checks. Source-reading AST tests run against the exact candidate blob tree, including unchanged tiny published testdata fixtures, not the mixed working source. Initial physical-WIP AST and missing-fixture artifact failures are retained, not credited.

The candidate's unchanged2,050-negotiation race still TIMEOUTS at45s (retained). That whole-history gate remains OPEN; the standalone allocation/ownership improvement does not waive it or prove a whole runtime speedup. Atomic normal-hook publication `dd1aa3b74e13d825cabd4b2bcebf754fda57157b` succeeded, preserving3,180 unrelated staged entries,3,810 working hashes and all non-parser staged engine changes. Published/index/working production manifests remain565/573/733; the eight-path publication contains only the decoder/cache component, tests/docs and its exact published freeze hashes.

Evidence: `.git/verification/parsed-state-cache/`. Whole9,800-cell/request/turn/default/full-game and complete AI parity acceptance are separate; no deadlines, histories, assertions, raw guards, actor checks, work CAS, factory admission or mandatory second validation may be weakened.
