# Final native opportunity bombardment

- [x] Verify released `CtpAi::BombardAdjacentEnemies`, `ArmyBombardOrderEvent`, `ArmyData::Bombard`/`ExecuteSpecialOrder`, `UnitData::Bombard`/`CanPerformSpecialAction`, and the retail Orders/Units records.
- [x] Test observer-only adjacent target selection, exact event binding, and locked physical vetoes.
- [x] Admit an ordinary bombard command at final empty-allocation `MatchResources` through the existing source replay and original work CAS.
- [x] Dispatch the bound `BombardOrder` before `EntrenchOrder`, army execution, and the existing Director closeout. Return the ordinary combat result and spend movement/action, not `BombRounds`.
- [x] Run focused chooser, body, queue-leaf, and policy-CAS unit tests; no AI integration or end-to-end coverage.
- [x] Audit the new retained-order reader: it only vetoes an already-ordered battery in the source callback, and is not part of persisted tile, fog, or city observation. Update the exact reader inventory.

Gates: sequential final empty matching, sole idle singleton non-air land/sea army with known action/order history and no fuel, nuclear, single-use, or cargo behavior. Only currently detected adjacent hostile field units are candidates; the locked body requires one eligible defender with no counterfire, active defense, or potentially lethal rounds. Known stronger final-action, rush, disband, script and Director gates are inherited.

This uses the ordinary field bombardment writer, not a new retail damage/RNG implementation. City bombardment needs native building and population callbacks and is not dispatched through the legacy city writer. Same-pass matching, mixed mode, death, and transport remain separate. The original adjacent city scan ignores current city sight (AI-104); that behavior is excluded.
