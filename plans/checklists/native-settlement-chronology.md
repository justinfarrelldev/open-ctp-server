# Native settlement chronology and live-site scoring

- [x] Verify the genuine own-city writer folds population, founding and acquisition into persistent empire bounds before the observer filter; losing a city does not contract the historical rectangle.
- [x] Check actual queued `MakePop` and `CityInfluenceChanged` order. The supported founding batch increases population monotonically, and its influence tails complete before the next target query. No missing growth event is synthesized.
- [x] Prove a real 18 → 19 → 18 population sequence changes a later native target without changing the final city population. This regression passed before the evaluator change.
- [x] Replace the populated-map evaluator refusal with current, authorized city penalties using the active strategy's distance. Score just the requested site's window, label the result an observer estimate, and reject incomplete or stale relevant inputs. Do not reconstruct the original hidden historical growth cache.
- [x] Permit owned land settlers to bid along a complete, currently observed route with an affordable first step. Preserve matching distance, viewer privacy, historical human Sort replay and ordinary locked body recomputation; continue toward the site with the existing matched `MoveOrder` chain rather than claiming a founding result.
- [x] Keep the populated result's estimated marker in retained Human Sort. Use the known neutral detour rather than rejecting after choosing a foreign route. Separate land and sea goal capability from target terrain knowledge.
- [x] Register real human and peacetime settler births without inventing an escort decision. Later same-turn matching can preserve spare squads only when replay proves no executable follow-up was omitted.
- [ ] Verify populated later-year settler production, movement, and founding through the native Driver. Join executable follow-up tasks, wartime escort, transport, and remaining governor gates.
