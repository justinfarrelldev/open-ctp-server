# Exact army boarding

`POST /game/{id}/embark` still accepts `{ "unit_id": "p1", "transport_id": "ship" }` for legacy single-passenger same-tile boarding. The exact contract is:

```json
{"boarding_version":"ctp2-army-boarding-v1","army_id":"troops","passenger_unit_ids":["p1","p2"],"transport_ids":["ship"]}
```

Use `unit_id` instead of `army_id` for independent selection; it names the first passenger. An army request must match the current ordered roster. All passengers and carriers must be owned, and each side must be co-located. Boarding is allowed on the same tile or from an adjacent tile directly into cargo; adjacent city boarding requires entering the city first. No intermediate land-on-water move occurs.

The ordinary engine checks geometry, capacity, compatibility and movement/fuel before changing membership. It then loads in reverse passenger order using the already calculated complete assignment. This excludes `CTP-TRANSPORT-001`; `ArmyData.cpp:6108–6233` checked and loaded in different greedy orders. `UnitData.cpp:4979–4985` removes boarded units from their armies. Boarding charges 100 movement and consumes FIRST_MOVE. It sets cargo before the fuel debit for refuel eligibility; successful refuel retains remaining movement as in `UnitData.cpp:531–579`.

The snapshot publishes viewer-owned boarding requests, not a reservation. The command rechecks the manifest against current authority, including at deferred execution. For non-native backed games, `ctp2-army-boarding-result-v1` preserves the exact receipt bytes across JSONB and restart, including the closeout of a queue containing a boarding request. Old receipts retain their original codec. Unloading is a separate command.
