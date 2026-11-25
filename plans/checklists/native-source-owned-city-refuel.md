# Final native owned-city refuel opportunity

- [x] Check `CtpAi_CreatedArmyEvent`, `Diplomat::ShouldEscortSettlers`, `GroupWithEscort`, and `ArmyData::GroupUnit`. A same-cell group retires the escort army while its unit survives; the current scheduler owns only actual unit/army death retirement. Do not invalidate its work or broaden production or matching to join grouping here.
- [x] Verify `CtpAi::ExecuteOpportunityActions` → `RefuelAirplane` → `GetNearestRefuel` considers owned cities and emits ordinary `MoveOrder`; verify `UnitData::CheckForRefuel` uses actual city arrival.
- [x] RED: demonstrate the missing sole nearby owned-city offer and ordinary arrival, including observer/canonical separation.
- [x] GREEN: admit a single idle, eligible aircraft to the sole known adjacent owned city, without competing airfields, through the existing original-work CAS and ordinary refuel move body.
- [x] REFACTOR/REVIEW: retain one shared proposal/arrival path for each facility. Verify ordinary debit/refuel, exact old-work CAS, city identity/ownership and hidden occupancy in focused unit tests; rerun the existing airfield tests including ZOC and active-defense veto. Leave the sequential final empty-allocation gate, matching and unit production untouched.

This increment does not admit an aircraft with a ranked scheduler task, larger rosters, multiple or competing facilities, transport/carriers, or simultaneous play. It uses the existing movement kernel's fuel-exhaustion refill and movement debit, not a new fuel or movement rule. No AI integration/end-to-end coverage is claimed.
