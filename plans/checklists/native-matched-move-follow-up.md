# Native matching after an ordinary MoveUnit

- [x] Verify `CtpAi_ProcessMatchesEvent`, `Scheduler::Process_Squad_Changes`, `Scheduler::Match_Resources`, `Plan::Commit_Agents` and `CTPGoal::Execute_Task` ordering against the released source.
- [x] Reproduce the next-cycle rejection with two retained squads and only one committed agent.
- [x] Check the remaining plans before exposing the move; decline additional executable tasks or unranked follow-ons that cannot be ruled out without inventing a scheduler result.
- [x] Run later callbacks for the exhausted case without dropping retained plans, re-enabling an agent, or resetting squad state. Recheck the retained traversal and deny changes that would require a new matching writer.
- [x] Check two retained squads, same-goal `AlreadyMoved`, an independent executable match, an unknown follow-on, and a terminal prior traversal that still contains an executable commitment through engine unit tests.
- [ ] Independently review the patch and validate in the combined native settlement runtime. Subsequent-year multi-squad Begin/Sort, populated Driver play and further ordinary actions remain separate gates.
