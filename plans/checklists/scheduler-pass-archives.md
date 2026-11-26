# Stable current/archived scheduler pass rows

- [x] Profile actual changed arrays before changing storage (see Huge-seven checklist): 6.66 MB exact prior work repeated in year three; no unchanged goal rows. Isolated PG patch-only improvement, but naive post-encode splitting costs ~205 ms.
- [x] Measure a typed, segmented encoder before committing to schema changes. Rev97 (all slots): materializing both slot and shell 32–33 vs 21 ms. In a comparison including a simulated final world join, emitting fragments once costs 24–26 vs 24–26 ms for whole slots; retaining contiguous shells for every changed or unchanged slot costs ~10 MB extra. Experimental canonical slot bytes match the ordinary writer. Not full-round evidence.
- [x] Implemented isolated Go archive slot codec (not yet active): exact split/join for both pass families, stable keys, untouched invalid/empty/null fields, malformed/missing/reordered members and bounded signed counts, including minimum machine integer. Tests verify a current→history transition emits only the changed shell and new current record. Full-section/SQL integration remains below. Position within family is shared across current→retired, not a digest or game authority.
- [ ] Integrate typed writer without reparsing/copying full hot slots. Preserve error order, exact canonical wire and independent ownership.
- [ ] PostgreSQL split/join symmetry, mixed legacy manifests, selective discovery, token-invalidating backfill, fresh and legacy migrations; retain receipts/CAS ordering.
- [ ] Compare real changed keys, transactions, CPU/memory and cold restoration to current representation; reject net regressions.
- [ ] Installed suite, sparse movement, deterministic trace and Huge-seven gate.
