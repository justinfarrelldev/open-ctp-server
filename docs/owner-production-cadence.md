# Owner production and rush-buy timing

New retail games pin `ctp2-owner-production-cadence-v1` with current-phase management and the versioned turn clock. Existing pins continue to use their historical behavior. The legacy owner cadence does not stand in for native lifecycle callbacks.

1. A rush-buy debits the owner and records the current queue occurrence and paid price. It creates neither shields nor a unit. The paid front cannot be removed or replaced; the rest of the queue remains editable.
2. Owner End funds the exact paid front. If the city changes owners before funding, it loses the former owner's paid intention.
3. Owner Begin runs ordinary production, resets that owner's movement and advances only that owner's retained orders. Hybrid conflict subturns do not trigger additional production begins. Simultaneous queued actions resolve before the new year begins.

This follows `CityData.cpp` (`PayForBuyFront`/`AddBuyFront`, `EndTurn`, `BuyFront`, and subsequent `BeginTurn`). An actual hostile entry before the defender's next Begin sees no prematurely created defender; after Begin it encounters the produced unit. No adjacent-hostile purchase ban or extra delay was added. The controlled reproduction does not establish the unknown sequence or pin in a live reported game.

Paid or funded work shows `awaiting-owner-begin` instead of a zero-net infinite wait, excluding `CTP-PRODUCTION-001`. An injunction still stalls it. The owner quote and debit use the same price calculation; unrepresentable or private-strength-dependent display prices are withheld. Exact owner-production receipts preserve the original projection across JSONB replay.
