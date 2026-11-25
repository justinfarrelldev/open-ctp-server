# Source production queue progress

New playable retail games pin `ctp2-source-production-queue-v1` with the published
owner-production cadence and original management timing. The rules projection
exposes `production_queue_version` and the contract feature
`source_production_queue_progress`. Generic catalog projection does not select the
profile. Unselected pins keep their existing production behavior; there is no
migration or native owner-clock fallback.

## List edits versus current-item changes

`edit-production` with omitted `operation` (or `"list"`) inserts, reorders or
removes nodes without spending city shields. Retained entries keep their exact
identity. `cancel-production` removes one identified node; `entries: []` clears
the list. For example, inserting the cost-225 Coracle ahead of a Warrior with 75
stored shields at a rate of 25 leaves **6 turns** for the head; the independent
full-cost Coracle candidate still takes **9 turns**.

To request the distinct current-item operation:

```json
{"city_id":"home","operation":"change-current",
 "queue_version":"ctp2-source-production-queue-v1",
 "entries":[{"item_id":"UNIT_CATAMARAN"},{"entry_id":"unchanged-tail"}]}
```

The first entry must be new canonical content and the entire original tail must
be retained in order. An empty queue accepts exactly one new front. A private
baseline records the stock and category from the city's actual birth (empty,
zero shields) or post-build owner begin; capture and revolt discard it. With a
current baseline, changing to its category restores its starting stock; changing
categories retains `trunc(beginning_stock * clamp(1 - raw_penalty * .01, 0, 1))`.
Repeated switches never compound losses. Switching to capitalization or
infrastructure resets stock and installs the chosen continuous head. Missing,
stale or foreign beginning history does not authorize replacement.

Ordinary owner-begin production can accumulate shields and divert public works
with an empty queue. Paid rush debits gold at payment, funds the exact front at
owner end, and can complete only at the next unblocked owner begin. A blocked
begin does not make its purchased shields available to a different head. Tail
edits remain legal, but requests to move, remove, clear or replace the paid head
reject atomically; retaining just that head clears the tail. Forced loss removes
only the funded addition, not preexisting stock, and sends no gold refund.

## Source and deviations

- `CityData.cpp:2535–2660,5567–5588` distinguishes `ChangeCurrentlyBuildingItem`
  from `InsertBuildItem`. `bldque.cpp:362,914,1260,1360,1496,1592,1615` edits nodes
  without resetting shields. `ConstDB.cpp:1255–1257` converts and clamps the loss
  percentage; the released `Const.txt` supplies 25. The pin stores the source
  file's SHA-256 and raw percentage.
- `CityData.cpp:1329–1339,2107–2132,5093–5105` accumulates nonnegative shields
  independent of queue occupancy and records beginning shields/category after
  build. The server checks signed32 stock addition and material-pool overflow
  before assigning either balance. It does not introduce new economy rules.
- `CityData.cpp:2628–2646,4827–4870` sets continuous flags without replacing the
  head, but `TryToBuild` requires a matching head. The server installs the
  selected continuous head rather than leaving a stale ordinary item queued.
- `EditQueue.cpp:987–1005,1697–1710` protects the bought front. `CityData.cpp:2252–2257,
  3714–3739,5596–5620` separates payment and funding but funds whichever front
  exists when the event runs and clears the buy flag before build. The server
  retains an exact-entry binding through delayed completion to prevent shield
  transfer. Explicit full-list requests do not silently rewrite to clear-tail.

Evidence: [scoped checklist](../plans/checklists/production-queue-progress.md).
This change does not activate native AI or establish full-game parity.
