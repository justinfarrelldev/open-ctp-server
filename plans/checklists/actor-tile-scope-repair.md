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

## Reviewer repair: borrowed PlayerBegin and retained factory inventory

- [x] RED against 51f1a627: PlayerBegin returned Canceled on its first borrowed poll and leaked capacity 40 instead of 18 after Background rebind. A KnownNone factory retained an untouched inventory through actual CityInfluence publication. A refusing ordinary participant factory also retained the successor.
- [x] GREEN: observe before PlayerBegin captures its context; do not add a poll. Disable lease hits and sparse read reuse for the lifetime of an escaped actor writer, including its other sessions and both factory entry points. Keep declared, unescaped saves on their original path.
- [x] Audit: tile-only, actor-record and governor copies converge on the journal fork; callback/closed-trial ingress checks roots before borrow. Phase-policy remainder copying can bypass the journal, so check at its copy sites as well (stale phase proof RED/GREEN). No change to Matching, End or clock.
- [x] Focused race tests and installed economic/record/callback checks pass. Separate PG16 restores of rev97: accept ends at rev101 (`41d0d85a…`); late refusal ends at rev98 (`bcca6082…`). Command order and all four ordered SQL row digests match the previous accepted/refused evidence.

Evidence: common git `verification/huge-seven/tile-factory-repair/{red-handlers.log,red-phase.log,race.log,installed.log,accept,reject}`. PG runs use `direct-execution/reject.sh`, its empty instrumentation overlay, and the unchanged `established-ai` probe/fixture.
