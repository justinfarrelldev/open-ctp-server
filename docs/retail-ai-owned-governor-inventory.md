# Actual owned governor inventory

## Native scope and newly audited defect

`Governor::ComputeDesiredUnits` (governor.cpp:1952+) counts current army members, then ONLY unit queue heads; queued tails and nonunit heads do not contribute. Its garrison pass (2295+) obtains `GetArmyPtr(cityPosition)` and immediately calls `units_ptr->Num()` without a null check. `World::GetArmyPtr` returns `Cell::UnitArmy`, which returns the nullable `m_unit_army`. `Cell::RemoveUnitReference` deletes/nulls an emptied list; cities occupy a separate cell reference (`World::InsertUnit`). A genuinely empty city cell therefore permits a null dereference. This is documented/excluded as **AI-049**, not reproduced in Go.

`UnitData::SetIsInTransport` (4979) deletes the unit from its army and clears the army ID. Cargo is not another independent army unit for these source counts. It also is not another physical garrison unit in the cell list. The server's actual embarked unit has an empty tile reference and a carrier reference; rejecting it for missing independent tile position would itself be a Go bug.

## Current owner producer

`ObserveOwnedGovernorInventory` consumes ONLY the current actor projection. It requires the explicit complete owner DTO contract and observer identity, validates the unit catalog and own live references, and produces deterministic own unit/type tuples, own unit queue-head types and current own-city garrison type rosters. Empty own cells and queues are explicit known empty slices. Missing contract/observer, stale city facts and unsupported off-map space membership remain unknown, not a complete empty/partial census.

The producer rejects duplicate own IDs/city cells, unknown own unit/head types and invalid cargo references. Cargo must have an actual own noncargo carrier and no independent army; an omitted cargo tile is valid. Nonunit heads do not inspect a later queued unit. Returned slices do not alias the projection or another observation. It performs no canonical lookup, game command, resource/RNG/ID mutation, map index or snapshot migration.

This is an OWN inventory, not a claim of complete foreign army absence at a city. Foreign units/cities/queues/types never change the result, even when their observed tile matches an own city. Do not use foreign garrisons as an invisible own-reserve subsidy (AI-001). This is also NOT native city-list execution order: sorting commutative inventory tuples by ID is safe, while the source coordinator still requires its separately persisted historical list.

## Source policy assessment bridge

`AssessObservedGovernorDemand` reobserves and binds exact actor/pins/revision/turn/roster, rejecting stale/mutated/foreign frames. It overwrites caller roster, cities and static demand policy with this current inventory and the active compiled original closure. Static unit ShieldCost/ShieldHunger come from the pinned runtime DB getters, not caller substitutes; the full unit-reference frame must match the pinned catalog. This increment initially kept PlayerCanBuild and native freight/empire production/city limit/transport facts explicit. The subsequent [native player-buildability producer](retail-ai-player-buildability.md) now supplies actual bound owner availability for its explicitly enabled profile, without inferring it from city catalogs; legacy explicit availability remains unchanged. The other dynamic facts remain explicit, not certified produced.

A literal source zero-hunger fixture carries role support2,7,14,17,23 with best U1/base ShieldCost10, yielding maximum shield cost630 despite a caller substituting900000 for cost/hunger. A unit U0 queue head increments U0 once, U1 tail zero times; empty garrisons remain incomplete according to compiled source policy. The bridge never mutates caller data.

## Actual acceptance and review

Actual ordinary founding Z/A consumes both own settlers and leaves two real empty owned city cells. Canonical restart and the observer producer return known empty own armies/garrisons safely, excluding AI-049. Separately, real leave/embark/leave/embark commands and per-command canonical reload reduce independent own inventory4->2; loaded cargo contributes neither independent counts nor cell garrison. An actual ordinary queue adds its unit head; actual ordinary cancellation removes it without changing physical units. No controller result or AI authority is inferred from the proposed command.

Tests also cover foreign-byte noninterference, independent slices, missing/stale/off-map facts, malformed own references, pin/identity/time/policy substitution, cancellation and nil context. A million unrelated projected map cells do not increase allocations: the producer never reads or indexes geometry. This is scoped inventory performance evidence, not whole-turn parity.

RED evidence: `/tmp/ctp-retail-ai-governor-inventory-red.log` contains missing APIs plus an initial fixture mistake referencing a nonexistent transport-step Reservation; the fixture was corrected to checkpoint the actual retained plan. The first integration GREEN attempt exposed a Go-port cargo-position assumption, corrected to accept genuine empty cargo tile references. Runtime REDs `/tmp/ctp-retail-ai-governor-inventory-completeness-red.log` and `...-cost-red.log` exposed missing observer/cell uniqueness and caller static-cost substitution; these are Go-port defects, NOT original CTP2 bugs. Review evidence: `...-inventory-review.log`.

## Remaining scope

Fresh native economic/rank/full-cell/city-buildability/freight/transport producers, global phase reconciliation and complete governor/controller activation remain unfinished. The subsequently enabled actual player-buildability producer is described above. No broad governor, map-analysis or complete-game parity requirement is checked from this inventory producer. Independent original-binary verification remains deferred.
