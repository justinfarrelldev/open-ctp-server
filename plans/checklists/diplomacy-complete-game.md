# Diplomacy completion — selected `source-v1` profile

- [x] Review ordinary declarations and attacks separately. `Diplomat::DeclareWar` cancels the ceasefire and closes both actual embassies; it does not call `SetHotwarAttack`. The attack/hostile capture body records the **victim's** incoming date (`regardevent.cpp`, `Diplomat::LogViolationEvent`), or unknown if the source clock is unavailable. A repeated ordinary introduction cannot erase a previously proven mutual `Player::ContactMade`.
- [x] Carry the coordinates of a detected independent foreign unit when terrain sight is absent (`UnitData::GetVisibility`). Do not add the tile or a map-sharing grant. The public type supplies an *estimated* force contribution, not the enemy's live HP, cargo or total strength.
- [x] Retain the actual BeginScheduler PRIMARY at the diplomatic release POST on the actor-event profile. Validate identity, serial, callback order and frame against that POST. A running game still requires live work. An ended game can validate the historical release without resurrecting the work cleared by victory. No migration or fabricated PRIMARY for an earlier release.
- [x] Check basic writer/reader regressions; play and restart an actual negotiation and compare a separate uninterrupted campaign. No new E2E suite or scheduler/terminal behavior.

## Played game

Used the existing short-deadline retail installation (`296-deadline-fixture.path`; warning and end year −4000), `source-v1`, and the ordinary native startup transaction. Generated the **seed 5** flat duel map with `world.GenerateWorld`. Before any player or unit was born, placed the second start at the first neighboring plains/grassland tile: French human `(14,8)`, Indian AI `(14,7)`. No terrain, assets, contact, attitudes, proposal, victory or live state were edited. The natural neutral player was provisioned normally. This is a configured opening, not a claim about random-start frequency. The rules hash was `5698fdf58ed7a3b5c1c7309df114e6defabc980e99a1e4cce6e9b1534672cc40`.

Two disposable PostgreSQL databases, each with its own game, receipt, event and outbox tables. Persistent connections were **not** required across process restart; no SQL history was reconstructed. The manual driver used the normal authenticated human service, native Driver and locked gateway for every body, a fixed clock and deterministic event IDs. No submit hook or substituted controller. The first run exited after the proposal committed. A new process opened the same database, loaded revision 9, read the SQL initiative hint and played the response. The second run played straight through.

| Revision | Committed result |
|---|---|
| 1–4 | Birth and mutual unit discovery, human public works, embargo, PASS |
| 5–8 | Ghandi sets public works, selects Stone Working, changes social policy twice |
| 9 | Ghandi proposes `request-end-embargo`, `dip:2:1:1`, direction 2→1, generation 1 |
| 10 | Selected actor remains Ghandi; initiative is French. Authenticated acceptance ends the French embargo. Duplicate same-key submission returned the same receipt ID, revision and projection; exactly one response receipt/event |
| 11–12 | Source Continue serial 69, BeginScheduler PRIMARY/POST serial 73 (frames 280/281). Ghandi founds Delhi, then PASS wins by `score_2300`; one terminal event, no live work or deadlines |

The AI's SQL facts were embargo-on at revision 3, proposal at 9, embargo-off and accepted enacted term at 10. Its retained diplomacy head had count 4, revision/sequence 10/10 (`7548ff6ec67c422edbbbab1300764911b45ad0590781e4d8683ac1a79a2ebc07`). The unrelated neutral got no diplomatic facts. Each database had 12 receipts, 12 events and 12 outbox entries. `cmp` matched both complete terminal JSONB exports, including RNG (seed 5, 141 calls, indices 31/7), and both ordered event payload histories. SHA-256 after `jq -Sc .`: state `37a398a8ebf434d4f0f583f86b846e5ae3e8741d8081ad756e449552546d80be`; events `627086b7d7ad39ea04feb17659bbe09a15d3d895abde2765bb5d98a32d7a7042`.

## Scope

This is a birth-to-victory sequential negotiation crossing a real process boundary, not autonomous 2300 AD play, proof of all term/mode combinations, or an original-binary trace. The [term audit](native-fair-negotiation.md) covers ordinary proposal/counter/threat effects; [actor-event retention](native-actor-event-retention.md) binds the private owner facts to actual work. The earlier `331-warm` year-two acceptance and year-three human handoff is separate evidence. Its later scheduler class issue remains out of scope. A separate unaltered-start experiment using extended settler vision found the missing detected-position projection; after that fix it reached proposal/answer, not victory. Neither run upgrades observer estimates, undisclosed foreign ranks or unjoined callbacks into known statistics.

Local verification artifacts: `.git/verification/native-catalog-activation/333-diplomacy-completion/` (manual probe, constructor bridge, logs, compressed JSONB exports and disposable SQL dump).
