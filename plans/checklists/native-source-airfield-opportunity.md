# Final native owned-airfield opportunity

- [x] Check released `CtpAi::ExecuteOpportunityActions`/`RefuelAirplane`, `Player::GetNearestAirfield`, and the ordinary Army move callback order.
- [x] Offer one ready, idle aircraft after the real final empty-allocation `MatchResources`, separately from scheduler goal tasks.
- [x] Recompute the observed one-edge owned-airfield move under the original locked work CAS; leave unrelated work bytes intact.
- [x] Bind the ordinary move and physical refill to the exact live `MoveOrder`, `MoveArmy`, `FinishMove`, `MoveUnits`, and post-move order callbacks. Preserve pending army execution and Director end handling.
- [x] Keep pre-submit refuel selection and proposal rebinding on observer-known tiles, occupants and ZOC; recheck canonical obstructions only under locked execution.
- [x] Veto unjoined `MoveUnits::CheckActiveDefenders` in the locked arrival check, including hidden hostile defenders. Do not synthesize interception, survival or its post-move callback.
- [x] Run focused chooser, hidden occupancy/ZOC, active-defense veto, physical debit/refill, and movement event binding tests. Do not claim generated-world Driver or end-to-end coverage from these tests.

This increment does not close the master opportunity-actions item. It excludes multiple armies or airports, owned cities, retained paths, carriers, combat, bombardment, and other refuel destinations.
