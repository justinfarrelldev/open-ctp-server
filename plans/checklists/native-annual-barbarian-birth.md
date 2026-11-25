# Native annual barbarian birth integration

- [x] Apply the physical birth slice at the clean `40d8844f` base without changing the legacy or hut paths.
- [x] Verify `Barbarians::AddBarbarians` → `Player::CreateUnit` → `World::InsertUnit` → `UnitData::DoVision`, including directional slot-zero contact and detector wake-up.
- [x] Verify `Player::GetNewArmy` tail-inserts `CreatedArmy` before neutral `BeginTurn`, while `AddUnitToArmy` is after-current. Register the actual singleton through the existing POST and discard its private, single-use pending provenance before publication.
- [x] Extend the focused annual callback regression for real scheduler IDs, forged queue rejection, reciprocal visibility, rollback and exact RNG draws. No AI integration or E2E test added.
- [x] Retain fail-closed handling of unjoined positive vision cases (installation/wonder effects, unsupported scripts, ambiguous wake or pole geometry, and missing nearby history). No route, settlement, scheduler-validator, freeze or master changes.
