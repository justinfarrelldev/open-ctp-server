# Native annual export removal

- [x] Review released `CollectResources`, `CollectOtherTrade`,
  `CalculateTradeRoutes`, tail dispatch, and payer/trader removal order.
- [x] RED: actual new collection leaves two of three exports unsupported;
  baseline does not queue either removal. Baseline also completes the annual
  callback despite having insufficient serials for the required batch.
- [x] GREEN: bind only outgoing resource shortages to the existing retained
  `CityBegin` and `KillTradeRoute` lifecycle; preserve older work and income.
- [x] Refactor and review: exact-fit earliest export survives; restart/drain
  removes the two later exports in source order, including endpoint/cell
  cleanup and first-trader deaths. Batch failure publishes no city/queue prefix.
  Run focused engine/rules, new-test race, and engine vet checks.
- [ ] Remaining trade and governor scope stays open; see
  [route lifecycle evidence](../../docs/retail-ai-native-route-lifecycle.md).
