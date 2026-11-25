# Native matching after an ordinary MoveUnit

- [x] Verify `CtpAi_ProcessMatchesEvent`, `Scheduler::Process_Squad_Changes`, `Scheduler::Match_Resources`, `Plan::Commit_Agents` and `CTPGoal::Execute_Task` ordering against the released source.
- [x] Reproduce the next-cycle rejection with two retained squads and only one committed agent.
- [x] Check the remaining plans before exposing the move; decline additional executable tasks or unranked follow-ons that cannot be ruled out without inventing a scheduler result.
- [x] Run later callbacks for the exhausted case without dropping retained plans, re-enabling an agent, or resetting squad state. Recheck the retained traversal and deny changes that would require a new matching writer.
- [x] Check two retained squads, same-goal `AlreadyMoved`, an independent executable match, an unknown follow-on, and a terminal prior traversal that still contains an executable commitment through engine unit tests.
- [ ] Independently review the patch and validate in the combined native settlement runtime. Subsequent-year multi-squad Begin/Sort, populated Driver play and further ordinary actions remain separate gates.

## Genuine later-cycle candidate: an owned ruin unit

- [x] Verify `MoveUnits` → `ArmyData::CheckTerrainEvents` → `GoodyHut::OpenGoody` → `Player::GetNewArmy`/`InsertUnitReference`. `CreatedArmy` is tailed behind the already-enqueued next `ProcessMatches`; it cannot be made available to that earlier pass.
- [x] Join the physical singleton reward to its actual `CreatedArmy` callback; retain its exact `MoveUnits` provenance. Before the callback, a proven pending army is not yet scheduler input.
- [x] Join `Add_New_Matches_For_Squad` on the cycle *after* `CreatedArmy`: add actual fresh-squad bids to retained plans against the existing pruned goal order, retain commitments, and separately admit the new pending body with original-work CAS. A newly registered squad is not evidence that another matching task executed.
- [x] Replay the same retained pruning and untouched old plans, append only actual fresh-squad bids in source type/priority order (stop a type on BAD), and publish one independent settlement approach pending at MatchResources.
- [x] Archive the exact first MoveUnit, reproduce the next pending bytes from saved predecessor data, and keep the original admission/work CAS separate for the second move. Verify fresh execution and both retained commitments in focused component tests.
- [ ] Independently exercise the joined ordinary-command path in the combined runtime. Scope is one ruin-born singleton and a second settlement approach, not all new squad, execute/founding or next-year behavior.
