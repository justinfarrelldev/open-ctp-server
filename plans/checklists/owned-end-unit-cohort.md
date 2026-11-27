# Owned End unit cohort

- [x] Approved boundary: already-detached Player.EndTurn handoff, not executionClone or public ReadOwned.
- [x] RED: require the owned inner unit savepoint to preserve the canonical graph/storage image without deep-copying its read-only Tiles.
- [x] GREEN: share the exact checked cohort kernel; standalone/cold wrapper still canonical-clones atomically. Only the lexical runNativeSourceEndHandoff owner selects the tile-read clone.
- [x] Preserve full ValidateState, codec and all non-tile normalization; skip Tile sort only after strict ID order on both raw input and actual codec output. Order is not codec/capacity authority.
- [x] Cold fallbacks for borrowed contexts, non-owned handoffs and unsorted IDs; revoke inherited proof on fallback. Kernel selection uses the actual captured context/root, not fields after a borrowed Err rebound.
- [x] Captured canonical/storage parity (owned, borrowed, unsorted, unowned, spare inventory); actual healing followed by late fuel-death refusal rolls back stock/health/ledgers/FIFO identically; borrowed rebound preserves output and Err count.
- [x] Targeted race and installed engine/service suites.
- [x] Actual combined-tip before/after PG97 accept/refusal and three-round command/callback/hash/SQL proof, including separately counted rollback-guard tile copies. Final committed-source replay is retained alongside the initial run.
- [x] Self-review and separate normal-hook implementation commit; independent review remains required.

Evidence: common git `verification/huge-seven/owned-end-cohort`. Baseline temporary integration is c71fa6d1: parent15dd2bf4 + tile architecture +600f1969 + closed-handler nil-root/proof-stripping repair. The proof generator reads CURRENT service/plan/codec sources rather than replacing them with a prior lane's stale overlay. Parent executionClone transfers are unchanged.

CTP2 mechanics are unchanged: the actual source-order UnitData::EndTurn cohort and heal/fuel/death functions still execute. The change is ownership preparation inside the enclosing rollback transaction; standalone endNativeSourceUnits retains its original atomic contract.


Initial combined-tip measurement: whole tile codec forks483→459 (24 background AI handoffs;3 borrowed human paths retain cold cloning), deep codec records4734156→4498956. Rollback guards remain380 forks /3724000 deep tile records and are counted separately. No executionClone or guard reduction is claimed. Final-source replay artifacts and exact source hashes are required before acceptance; copy-count reduction alone does not establish wall-time improvement.
