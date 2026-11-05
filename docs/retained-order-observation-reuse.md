# Retained journey intent is not a fog dependency

`UpdateAfterCommand` now excludes only `State.MovementOrders` from its exact
observation-input comparison. A retained target/member/origin binding describes
future intent. It is not a current visible tile, city, inspection or sight fact.
Every other state field still participates, including complete Units, Phase,
Fog, Rules and native/source roots. This is not a command-kind permission table.

Actual set-order may wake/defortify or immediately move a unit. Actual resolution
may change terrain, units, native callbacks or phases. Those differences still
force the original complete Update; the optimization only runs when the actual
post-state proves all observational inputs unchanged. Cancel/prune/no-op intent
changes can reuse the already-recorded PRE-command boundary. Full projection is
always rebuilt from current orders; owner-visible future journeys are not dropped
and foreign journeys are not disclosed. All order/state invariants still validate
before reuse. No canonical state, source authority or order is reconstructed.

## Dependency review and future changes

Reviewed `visibility.Update`: ValidateState; NewInspector and pinned runtime;
visibleTiles/MovementSight (actual positions, visibility radii, LOS terrain,
city/unit sources, active radar); tile/city observation fields and current turn;
Inspector EffectiveTerrain/Tile/CityArt and native movement/economic display;
river geometry and current revision; city effects with source timers omitted.
No future MovementOrder is read on these observation paths. Native display uses
current actual tile/environment/economic histories, not a whole-state order hash.
Actual order validation remains in ValidateState.

The engine's production order selectors occur only in normalization/cloning,
order execution/cancellation/pruning/validation. Visibility selectors occur in
fresh ProjectContext/legalActions and the exact-comparison exclusion. An AST
inventory alarms on new literal selector readers, requiring renewed review.
The mixed working branch's existing empty-order manual-cancel reader is separately
body-fingerprinted; its uncommitted mechanics are preserved, not published here.
This inventory is an expansion alarm, not a formal proof against arbitrary
future reflection/callbacks/implicit whole-state serialization; such additions
require re-auditing this boundary as well. New State/City fields continue to enter
the complete default comparison automatically, never an allow-by-default schema.

CTP2 `Vision.cpp:166-194` AddVisible/RemoveVisible uses actual positions/radii,
not queued journey intent. The existing Go ordinary set-order wake/move behavior
is unchanged. No original CTP2 bug was found/retained by this optimization, no AI
flaw count is added, and no source profile is activated.

## Red / green / regression scope

* Actual exhausted ordinary set-order on a canonical 9800-cell world retains its
  future path without changing any Unit. Unchanged parent allocation RED still
  did full fog work. The first synthetic fixture was not normalized: Apply sorted
  Tiles, correctly forcing fallback; the fixture was canonicalized and exact
  parent RED re-proved before final acceptance. Final race compares1546 full vs286
  scoped allocations; no test budget/assertion was relaxed.
* Set+cancel compare complete resulting state, four full viewer projections and
  canonical restart on sparse/dense9800 authority. Changed position/radius/phase/
  city/terrain force fallback; invalid orders still reject with identical errors.
  Hidden remembered terrain/name stays stale; neither caller snapshot is mutated.
* Actual TEMP PostgreSQL service/store restarts in sequential, long_turn,
  simultaneous and hybrid compare every command against engine+complete Update,
  complete persisted authority/events and fresh full response projection. Immediate
  modes positively retain then cancel a real exhausted order; queued modes retain
  ordinary policy behavior. Replay preserves authority/receipt/events/outbox with
  ID/RNG sources that panic if reached. Foreign-view order privacy is checked.
  These are synthetic legacy fixtures, not authentic source-CAS/native-birth or
  terminal whole-game/whole-turn acceptance.
* The unchanged legacy JSONB storage codec normalizes raw queued-envelope key
  order. The full-update reference goes through that SAME actual SQL codec before
  strict canonical equality; this is not a claim of uninterrupted legacy raw-byte
  identity across JSONB. The fresh response still compares its complete semantic
  projection, and legacy stored receipt replay compares complete semantic JSON.

## Measurements and limits

Three 3-iteration warmed CPU boundary samples, 9800 cells:

| Boundary | Full | Scoped | Allocation bytes full/scoped |
|---|---:|---:|---:|
| Sparse | 5.41-5.67ms,1544-1549alloc | 3.76-3.86ms,278-297alloc | 1.365MB / 1.409-1.412MB |
| Dense | 23.51-27.17ms,109320-109342alloc | 21.46-23.60ms,2542-2591alloc | 10.47MB / 11.68MB |

The exact full-state comparison has an explicit transient memory cost, especially
for dense detached fog graphs; no cross-request cache or extra authority exists.
CPU request pipeline (PRE fog + real command + post fog + full fresh projection +
canonical bytes) is 30.01-30.60ms full versus28.55-30.98ms scoped, overlapping small
samples. No meaningful universal whole-request speedup is claimed from these
samples; allocation reduction is clear (6267-6274 vs4989-5026). This excludes SQL,
network and complete AI/annual turns. Broad changed-viewer/cell maintenance, other
provider/planning dependencies and all whole-turn parity requirements remain open.

## Regression gates

All405 top-level/1123 named consumer+service normal cases pass. Full consumer
races292top/911named and actual TEMP SQL service races113top/212named pass without
skips. Complete AI normal includes525 tests plus the snapshot fuzz baseline
(526top/967named), no skips;524top/963named AI race tests pass. The pre-existing
2050-round diplomacy race remains an explicitly open45s timeout, not a waived
full-AI gate. An initial AI normal run omitted DSNs and skipped SQL cases; the
complete final actual-DSN rerun passes. Working owned/source selector audit,
new sparse/dense/private-memory cases and actual four-mode SQL run pass; same
working672/isolated556 freeze scopes, vet/build and unchanged normal hook pass. No whole native/default activation or entire parity completion claim.

Evidence prefix: `/tmp/ctp-ai-parity-recovery/order-fog-*`.
