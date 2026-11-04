# Legacy annual city-goods preparation

Performance only: no source/native annual semantics, gameplay, rules, receipts,
visibility, order, RNG or callback/admission changes.

`recalculateRoundForCompletedTurn` formerly scanned every tile separately for
every legacy city's radius-one goods. The new preparation is local to that one
annual pass, after terraform. Fewer than16 cities retain the old linear path.
Native annual context collection and one-off founding/ruin lookups are untouched.

The index stores FIRST referenced center handles and actual coordinate handles,
not goods or permissions. Every query reads current GoodID, applies the old exact
adjacency predicate, deduplicates good strings and sorts the result. The center's
own good remains eligible. Missing center returns nil; valid empty center returns
nonnil empty. Tiny wrapped neighbors are deduplicated before processing.

Duplicate relevant IDs, coordinate aliases, outside-grid tiles, invalid/huge
geometry and extreme legacy integer arithmetic fall back to the complete old
getter. This optimization does not silently correct legacy overflow semantics.
Tile backing replacement, length changes and changed topology also fall back;
topology metadata is owned. The remaining in-place geometry immutability boundary
was reviewed through city production/wonder/pollution callees. GoodID is not cached.
This preparation is NEVER retained across commands or arbitrary mutable callbacks.

## Evidence

- API RED distinguished from actual runtime full-scan RED:9800 candidates versus
  at most9. A late review found and reproduced stale replaced-root goods; current
  root/topology guards fix it without weakening the oracle.
- Verbatim prechange goods getter plus complete original annual body retained as
  test-only oracles. Full canonical annual results compare sparse/dense9800-cell,
 32-city worlds under legacy/flat/Earth/Donut geometry; caller state is unchanged.
  Alias/extreme/outside/tiny-wrap/empty/missing/current-added/changed/cleared-good
  and root/topology replacement cases preserve old outputs.
- Paired CPU-only9800/128-city/5-iteration samples (three independent samples):
  old full scan23.33–24.44ms, prepared INCLUDING construction1.02–1.11ms.
  Allocation bytes13,696→484,128; allocations374→390. The transient ~470KB index
  cost is explicit. These are goods kernels, NOT complete turns/SQL/network/AI.

Closure verification: all1124 engine top-level/2015 named normal tests pass in
bounded exact batches (ten initially skipped SQL tests were separately rerun on
real TEMP PostgreSQL and passed; skips themselves receive no credit). Relevant
131 top-level/178 named actual races,893 full consumer races and7 actual
SQL/CAS/replay/authority race cases pass without skips. Engine vet, full production
build and freeze550 pass; unchanged normal commit hook remains required.

All ordinary validation, native quote/admission roots, callback isolation and
canonical annual persistence remain authoritative. Full AI/source acceptance and
remaining request-efficiency candidates are separate requirements.
