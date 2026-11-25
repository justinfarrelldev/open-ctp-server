# Native AI delivery audit

This audit is for the selected retail `source-v1` profile. Default games and games born with earlier immutable pins are not migrated. The original binary was not executed for differential verification.

| Boundary | Source and server evidence |
|---|---|
| Data and decisions | [Decision-family audit](decision-policy-acceptance.md) distinguishes the selected 12-file, 173-record installation from fixed rule fixtures. See [original defects and deliberate exclusions](../../RETAIL_CTP2_AI_FLAWS.md); parity does not mean reproducing crashes, omniscient goals or controller-only subsidies. |
| Information | `CtpAi::AddGoalsForArmy` broadcasts a new army; the server instead requires a currently detected target. Terrain sight is not itself foreign-city detection. [Observer consumers](observer-consumer-orchestration.md), [goal lifecycle](native-source-goal-lifecycle.md). |
| Allocation and bodies | `Scheduler::Match_Resources`, `Goal::Execute_Task`, `CTPGoal::Compute_Raw_Priority`: selected goals bid under the active budget; retained work identifies the precise subject, and ordinary commands own physical effects. [Mixed dispatch](native-source-match-dispatch.md) distinguishes real failure, unissued child deferral and spent members. |
| Economy | `Governor`, `BuildFront`, `CityData` and `GaiaController`: a funded front does not itself mint a unit, an undeliverable front does not consume rush gold, and a paid improvement advances through its ordinary turn body. [Mature turn evidence and scope](native-governor-playability.md). |
| Diplomacy and terminal | `Diplomat::DeclareWar` is not a successful incoming attack. `NewTurnCount` retirement and score publication run at their real boundaries. [Negotiated victory from birth and restart](diplomacy-complete-game.md) compares actual state and event streams; [terminal audit](../../docs/native-terminal-lifecycle.md) separates the other victory writers from played outcomes. |
| Authority | Controller selection and pending replies are scheduling hints. Original actor/work CAS and locked ordinary legality govern submission. See [mixed replay](native-mixed-planning-replay.md), [event retention](native-actor-event-retention.md), and [gateway/RNG](native-gateway-rng-continuation.md). |
| Scale | [Generated 9,800-cell world](native-huge-map-cycle.md). Same-build replay hashes and receipt counts measure deterministic progression; throughput timings are measurements, not a GUI latency guarantee. |

**Combined candidate:** on top of `beaaf821`, the staged tree `6d5a980a8f5f6ccb8d7b4214234bc506d23695b4` passed `go test ./... -count=1` (including the existing fullgame suite and exact freeze inventory), `go test -race ./... -count=1` and `go vet ./...`. These commands selected the client retail installation and a disposable PostgreSQL connection. Local gate outputs are under `.git/verification/native-catalog-activation/335-final-*`.

In the final 9,800-cell run, a generated game founded a city, entered year two and accepted the next human HTTP command at revision 13 with 13 receipts. The 13 ordered canonical hashes matched both preceding combined runs. Under concurrent gate load the entire probe took 332.29 s; the year-two human command took 79.02 s. This proves functional progression and reproducibility, **not interactive responsiveness**.

No live game, original installation, or client files were changed for acceptance. The user waived identification of Game 241's historical client action; the reproduced server defect was fixed: [what the retained state does and does not show](game241-warrior-city-attack.md).
