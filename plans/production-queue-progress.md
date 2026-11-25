# Source queue-list edits versus current-item replacement

Required November9 queue75stock bug; no historical save support/migration/client
writes. Basic TDD and source review; parent owns the commit and freeze.

## Explicit operation contract

- Existing edit-production ordered `entries` is a queue-LIST operation by default:
  source InsertBuildItem->InsertBefore / MoveNode / RemoveNode / Clear manipulate
  nodes, not city stock. Preserve stock and every retained entry identity, including
  inserting UNIT_CATAMARAN before Warrior75stock. Clear/cancel also don't invent a
  stock loss. This does NOT imply all source current-item changes preserve progress.
- Add explicit version-selected edit operation `change-current` for the distinct
  CityData::ChangeCurrentlyBuildingItem operation. It must replace exactly the
  front with a fresh canonical item and retain the original tail/identities.
  Same beginning-owner-turn category restores recorded beginning stock; another
  category retains truncated stock*(clamp(1 - rawConstPenaltyPercent*.01,0,1)).
  Repeated edits use the SAME actual beginning baseline, never compound losses.
  Capitalization/infrastructure reset stock0 as the released early-return paths.
- Wrong operation/version/shape/current owner/unknown baseline reject atomically.
  No caller-provided stocks/categories/costs or inferred source/work authority.

## Version, clock and state

- Explicit bounded/closed runtime production-queue policy with complete Const.txt
  source SHA/raw CHANGE_CURRENTLY_BUILDING_ITEM_PENALTY; preserve source float/clamp,
  reject ambiguous/nonfinite source. Generic catalog projection does not activate it.
- Supported new playable retail startup selects policy with existing supported
  owner-production cadence and original management timing. Native source profiles
  require actual native callbacks and cannot borrow this legacy owner clock.
- A closed optional city baseline records actual birth (source empty constructor,
  stock0) or real beginCityProduction completion, rebound after completion callbacks:
  policy/rules/owner/turn/category/stock. No loading-time history fabrication.
  Drop/rebind appropriately on capture/revolt/loss; owned copies and strict codec.
- Paid rush remains exact-front bound. List/replacement/cancel cannot move/remove
  the unconsumed paid head or transfer/refund its payment. Tail edits remain legal.
  On selected pins, retain the added shields on the existing paid marker from
  owner end until actual build; if a begin is blocked, its replaceable baseline
  excludes pledged shields. Forced loss removes paid funding, not ordinary stock.

## Verification

Exact75Warrior->CATAMARAN225/rate25 ->75stock/6remaining, not0/9. Full matrix for
same/different category, insertion vs explicit replacement, future-entry edits,
remove/clear/repeated edits/continuous/cancel/funded rush, stale and invalid atomicity.
Actual constructor and owner begin in all four modes; head versus catalog
forecasts; canonical/TEMP SQL restart, receipt replay, privacy, cancellation and
late rollback. Verify the source in `CityData.cpp`, `bldque.cpp`, `ConstDB.cpp`,
and `EditQueue.cpp`; document continuous stale-head, signed stock overflow and
paid-front transfer exclusions. No new AI integration or E2E.
