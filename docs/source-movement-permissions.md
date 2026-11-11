# Source-mask movement admission

November6 playtest item1 exposed a Go adapter defect: ShallowWater and Sea were
both reduced to DomainSea. The imported complete movement flags were present but
ordinary execution, route preparation and viewer offers did not enforce them.
This is not a newly discovered original CTP2 flaw.

The shared rules kernel now follows released `cellunitlist.cpp:37–96`, preserving
common mask intersection versus per-member fallback, own-city, current roads and
active owner AllBoatsDeepWater exceptions. The existing actual-cell-roster reader
uses the same scalar kernel; moving cohorts do not pretend to be actual complete
cell rosters or fabricate physical history. Pinned definitions/current retained
native environment supply masks. Unsupported selected facts do not fall back to
lossy domains. Old pins without the source connectivity profile retain legacy
handling; existing source-mask pins are applied, not rewritten.

An ephemeral immutable-state SourceMovementCellReader prepares connectivity and
indexes overlays/cities once, memoizes owned cell permission facts and reads the
owner wonder exception once. Route indexes and projection planning reuse it.
Rebuild it after any mutation/callback. Immediate execution prepares fresh facts.
No actor, original-work CAS, locked factory, occupancy, fuel, movement budget or
post-verifier validation is granted or removed by these facts.

Visible TilePlanning.source_movement publishes current cell permissions only;
public pinned unit mobility supplies complete masks. Legal actions, human/AI
planning, prepared server routes, ordinary moves and retained journeys share the
policy. Movement planners copy the consumed facts/mobility, avoiding mutable
reconciliation aliases. No current hidden tiles, foreign roster or foreign
wonder census is exposed. Remembered/unknown geometry does not certify current
native environment or road permissions.

## Final source review: global wonder obsolescence

`wonderutil.cpp`'s `FOREACH_WNDR` calls `wonderutil_IsObsolete:361–380`, which
checks every existing player, not only the wonder owner. Final review found the
Go boat exception checking only its owner's advances. Both ordinary and native
catalog branches now use the existing single global-obsolescence kernel, moved
without duplicating its native wonder-effect consumers. Foreign discovery disables
the owned exception; unrelated discovery does not; missing actual foreign history
denies rather than inventing non-obsolescence. Only the owned movement permission,
not foreign advances or inventories, reaches projections. Original C++ is correct:
this is another Go integration bug, NOT a new original-source flaw/count.

## Current evidence

`.git/verification/source-movement-permission/` retains actual runtime REDs for
ordinary admission and projected path acceptance, separately from fixture setup
failures. Source-kernel exhaustive mask/branch/exception oracle races×3 pass.

- Coracle shallow-only versus unrestricted Longship source masks; current own
  city, active owner wonder, destroyed/obsolete/foreign wonder and unknown mask.
- Real imported UNIT_CATAMARAN and UNIT_LONGSHIP, actual ordinary Apply, prepared
  path and retained movement/restart equality; stock capacities1 and2 asserted.
- Actual projection → adjacent coast/deep legal actions and paths, plus detached
  planner facts/mobility; projected focused races×3.
- Source-cell/movement/index/retained tests and full visibility races pass.
- Isolated568-production-file delivery candidate:104movement/route engine races,
  ALL224visibility races, ALL555AI normal and ALL249rules normal; exhaustive source
  mask/exception and real AllBoatsDeepWater importer races; real standard vet/build
  and permanent freeze568 pass. Compiler/vet views and source-reading CWD agree.
- Actual ordinary service/TEMP PostgreSQL: imported CATAMARAN versus LONGSHIP in
  ALL4modes, real membership/CAS/rejected-deep-ocean immutability, legal coast/deep
  counterpart, late outbox failure/full SQL rollback/same-key retry, reconstructed
  receipt replay with panic ID/RNG providers, and REAL deferred round-close body
  execution. Legacy receipts preserve exact complete JSON meaning through JSONB,
  not an unsupported opaque-byte guarantee. No alternate executor.
- Current global-obsolescence source consumers rerun as complete30-top exact race
  inventory after helper relocation; current real vet/build/freeze742 pass.

Evidence records setup failures separately: an unrelated combat fixture dependency
was removed from the imported movement test, source-reading CWD/asset materialization
was corrected without changing original assets, and the SQL fixture preserves real
terminal persistence instead of suppressing a legitimate terminal result. No skips,
deadline increases, expected-hash changes, history shortening or policy widening.

This is not a deployment, historical-game pin repair or complete native source-year/
AI-work-factory/full-game/default-controller acceptance. No client/source/live assets
changed. The other five playtest issues and entire AI parity objective remain open.
