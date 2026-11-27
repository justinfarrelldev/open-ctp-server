# Tile scope ownership repair

- [x] RED: actual CityInfluence borrowed Err rebound leaks inventory capacity40 instead of cold18.
- [x] RED: actual KnownNone factory handoff leaks the same capacity.
- [x] RED: entered FinishBegin forwards a phase proof that leaks first-pass generic capacity19 instead of next-policy cold18.
- [x] GREEN: observe borrowed contexts/root rebinding before control transfer; block lexical proof reacquisition for that interrupted session, even after Background rebound.
- [x] Bind proofs to their session State root; known trial creation explicitly rebinds, ambiguous root replacement revokes.
- [x] Revoke the writer's proof epoch before either factory API, including KnownNone and error results.
- [x] Forward phase-tail proof only when the actual tile output has a packed fixed-point proof AND the non-tile remainder matches. Ambiguous output is copied but never certified.
- [x] Route existing session polls through pollContext without adding/reordering Err calls. Audit delegated context paths: borrowed scope is blocked at checkRoots/canUse before lending ctx, not merely at directly grepped polls; annual session and captured director publication polls are included.
- [x] Race tests: scope regressions, cancelled/delegated rebound, root replacement, factory refusal, existing FIFO rebound regressions, collection audits and actual CreateBuilding→ZeroProduction late rollback.
- [x] Measured PG97 accepted/late-refused actor scripts pass at expected revision101/revision98 hashes.
- [x] Three-round exact command/callback/hash/SQL differential on repaired build; combined15dd2bf4 integration also measured separately in owned-end-cohort.
- [x] Atomic repair commit with normal hook; integration review remains required.

Evidence: common git `verification/huge-seven/actor-tile-scope-fix` (RED/GREEN logs, race.log, installed.log, after/pg97-{accept,reject}, generated current-source overlays).

## Parent integration

`closedRecordHandlerTrial` is not present on this worker branch. In the combined implementation, call checkRoots before reading state.AIObservationTrace (nil-root regression), and call trial.revokeTileReadLease() when stripping Sources. A closed handler cannot inherit the caller's lexical ownership proof. Known trial creation uses bindTileReadLease after assigning the new root; do not copy a State-root binding blindly. Parent owns executionClone/prefix transfers; this repair does not change that path.

## Next boundary

Prioritize the already-owned actor End handoff/unit-End/WorldBegin family (81 measured deep tile forks), not parent-owned executionClone. Preserve standalone atomic wrappers, cold/borrowed contexts, normalization/error chronology and positive disaster ownership. No next-boundary implementation is included in the repair commit.
