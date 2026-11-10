# Controller digest predicate — request efficiency

Scope: remove allocation from the existing lowercase SHA-256 spelling predicate,
without caching admission, changing callers, or changing accepted bytes/errors.
Part of the full request-efficiency / AI-parity objective, not whole-turn proof.

- [x] RED: existing valid digest recognition allocates; require allocation-free recognition with the unchanged accepted language.
- [x] GREEN: bounded ASCII predicate; independent frozen old implementation oracle, every byte/position, malformed/Unicode/bounds and concurrency coverage.
- [x] REFACTOR/review: retain caller validation and error chronology; focused races, fuzz, benchmarks and wider consumers/freeze/vet/build.
- [x] Coherent atomic publication through the unchanged hook, preserving unrelated staged and working changes.
- [ ] Whole unchanged 2050-negotiation race deadline and sparse/dense 9800-cell requests/turns, all four modes, native Driver/defaults and full AI acceptance (parent gates remain open).
