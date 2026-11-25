# Native settlement chronology and live-site scoring

- [x] Verify the genuine own-city writer folds population, founding and acquisition into persistent empire bounds before the observer filter; losing a city does not contract the historical rectangle.
- [x] Check actual queued `MakePop` and `CityInfluenceChanged` order. The supported founding batch increases population monotonically, and its influence tails complete before the next target query. No missing growth event is synthesized.
- [x] Prove a real 18 → 19 → 18 population sequence changes a later native target without changing the final city population. This regression passed before the evaluator change.
- [x] Replace the populated-map evaluator refusal with current, authorized city penalties using the active strategy's distance. Score just the requested site's window, label the result an observer estimate, and reject incomplete or stale relevant inputs. Do not reconstruct the original hidden historical growth cache.
- [x] Permit owned land settlers to bid along a complete, currently observed route with an affordable first step. Preserve matching distance, viewer privacy, historical human Sort replay and ordinary locked body recomputation; continue toward the site with the existing matched `MoveOrder` chain rather than claiming a founding result.
- [x] Keep the populated result's estimated marker in retained Human Sort. Use the known neutral detour rather than rejecting after choosing a foreign route. Separate land and sea goal capability from target terrain knowledge.
- [x] Register real human and peacetime settler births without inventing an escort decision. Later same-turn matching can preserve spare squads only when replay proves no executable follow-up was omitted.
- [ ] Whole-driver acceptance of later-year settlement across generic matching and transport is separate from the settlement-specific unit checks below.

## Settlement-specific running controller

- [x] Replay a native zero-population constructor split from its first `MakePop` by a history page. A partial event checkpoint may retain it, but not a standalone planning snapshot or a completed parent. Restore the intermediate growth extent before selecting new goals.
- [x] Filter candidates before spacing and goal quotas. Require current, complete scoring, neutral visible terrain, no influence, no observed adjacent city and no disclosed foreign occupant. Refresh saved goals after changed terrain, influence, growth or loss of sight; a retired goal does not reserve a replacement slot. This is an observer policy, not a hidden-world legality oracle.
- [x] At `ComputeDesiredUnits`, cap additional AI settler demand by distinct compatible active/pending sites after owned units and production commitments. Keep a single scout-settler allowance when the map is incomplete. `ChooseNeededUnit` reads `Maximum`, so cap that counter as well and spend it when a governor actually queues the settler.
- [x] At `CreatedArmy`, register the actual singleton. Do not run retail `GroupWithEscort` as an automatic side effect of a birth, including at war. No unrelated army is moved or retired; any escort needs its own later order.
- [x] Recheck the matched singleton, settlement domain, current site and next step before proposing ordinary movement or founding. Unit checks cover the approach, arrival, and a site blocked between decisions. The ordinary mapper emits `MoveUnit` or `FoundCity` with its existing work CAS; a proposal is not a successful founding receipt.

Source checks: `ai/mapanalysis/settlemap.cpp` (`HandleCityGrowth`, `GetSettleTargets`), `gs/gameobj/UnitData.cpp` (`UDUnitTypeCanSettle`, `Settle`), `ai/CityManagement/governor.cpp` (`ComputeDesiredUnits`, settler production selection), `ai/ctpai.cpp` (`CtpAi_CreatedArmyEvent`, `GroupWithEscort`). General matching continuation, transport and whole-driver coverage are separate. No E2E run is claimed here.
