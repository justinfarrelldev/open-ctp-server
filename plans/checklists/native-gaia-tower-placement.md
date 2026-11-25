# Native Gaia processing-tower placement

- [x] Read released `CtpAi::BeginTurn`, `GaiaController::BuildProcessingTowers`, `terrainutil_CanPlayerBuildAt`, `Player::CreateImprovement`, `TerrainImprovementData::Complete`, and the Gaia completion post callback; verify the shipped processing-tower effect.
- [x] Join one clean, currently seen actor-owned placement per eligible AI BeginGaia, independent of the fifth-round governor branch. Recheck terrain, advance, ownership, sight, cell conflicts, and the real material balance in the ordinary CreateImprovement tail.
- [x] Use the shared paid work constructor, advance through the actual AddTurn/Complete events, install the DB record and installation flag, and update Gaia count/coverage only after physical completion. Ordinary city turns recognize the work. Funded births can coexist with owned processing towers; unrelated installation histories remain unsupported.
- [x] Basic callback tests cover off-cadence exact-cost placement, pending/complete restart, one debit, stable RNG, installation sight, and coverage; negative cases cover fog/ownership and insufficient or stale materials. No new AI integration or end-to-end test.
- [x] Continue spaced placements beyond the minimum for unmet coverage. Teardown removes the completed paid object, installation, coverage and sight.
- [ ] Full ranking/batching, allied or conflicting cells, milestone SLIC announcements and foreign installation vision/contact histories remain separate.

The narrow selection avoids the released source's `ComputeTowerPositions` loop's empty `front()` when affordable materials remain after candidates run out, and does not reuse `ScoreTowerPosition`'s process-global optimum or signed map-area square. It does not use `NewCoverageFrom` (counts already covered cells, with integer division). Completed towers feed the existing native coverage recomputation; this does not claim source geometry or original-binary parity.
