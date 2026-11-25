# Autonomous native governor public works

- [x] Trace `CtpAi::BeginTurn`, `CityData::GetUseGovernor`, `Governor::PlaceTileImprovements`, `GEV_CreateImprovement`, and the ordinary paid work/completion body.
- [x] RED: focused retained BeginGaia fails to queue a funded yield project on base; multi-city BeginRoads blocks, the robot's unset human toggle initially suppresses implemented placement, and an initial cancel leaves an orphaned cell handle.
- [x] GREEN: use the actual owned city roster, current sight, retained balance and active strategy cap/reserve; queue source record ordinals without debiting at selection. Use the ordinary per-terrain body at the real global tail and retain the pending cell object through paid completion or removal.
- [x] GREEN: propose only missing road segments that reduce movement cost on a known intercity path over owned land, and recognize a completed connection. Do not infer a path through fog or from foreign state.
- [x] Review source event order, binding, reload, shared pricing, strict cumulative reserve, caps, mutable targets and removal. Document selection approximations in [public-works policy](../../docs/retail-ai-public-works.md). No AI integration/E2E tests.
- [x] RED/GREEN: earlier spending can bring a queued project to the strict reserve boundary; recheck in the locked ordinary callback before allocating or debiting. Reject missing Gaia history without a panic.
