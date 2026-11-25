# Production candidate forecasts

When a gameplay snapshot advertises `contract.features.production_candidate_forecasts`,
`cities[].production_options.candidate_forecasts` can supply estimates before
anything is queued. The separate `production_forecast` describes the active head
and still reports `no-target` on an empty queue.

The nested observation inherits its `city_id`, `revision`, `content_hash` and
`operation` from `production_options`. For example, a pinned fixture with a
160-shield Warrior and 20 effective production returns:

```json
{
  "version": "ctp2-production-candidate-forecasts-v1",
  "player_id": "account-7",
  "turn": 1,
  "status": "available",
  "rate": 20,
  "assumption": "full-cost-at-current-effective-rate",
  "estimates": [
    {"item_id": "UNIT_WARRIOR", "adjusted_cost": 160, "status": "estimated", "turns": 8}
  ]
}
```

- Only complete production options for a currently observed, viewer-owned city
  get the nested observation. Phase/queue restrictions still apply to the parent;
  complete-empty options return `estimates: []`. This is not a replacement preview
  or a new command permission. The snapshot operation is `append`.
- Match estimates to offered items by `item_id`. Use `adjusted_cost`, not the
  catalog price, when showing candidate estimates. Each finite estimate uses the
  full price and assumes constant current production. Stored work and rush funding
  never reduce the candidate price or duration. An append estimate does not
  include time spent waiting behind the existing queue.
- `rate` uses the current city economy and the execution public-works allocation.
  The observation is `available` at a positive rate, `stalled` at a known
  nonpositive rate (including injunction), or `unavailable` when the rate is
  unknown. A candidate is `estimated`, `stalled`, `unavailable`, or `continuous`
  (capitalization/infrastructure). A missing cost, rate or turns is not zero.
  When a legacy AI unit/building price can reveal private rival strength, it is
  withheld even if the city rate is known. Unrepresentable prices or allocations
  are not published as if valid; this observation does not change execution.
- Use only the matching viewer, city, turn, revision, rules hash and operation;
  discard estimates on refresh or mismatch. The feature flag describes support,
  not availability for every city or phase. Execution revalidates commands.

## Source boundary

Released `EditQueue.cpp::UpdateChoiceLists` passes full unit, building, and wonder
prices (lines 674, 727 and 795) to `CityData.cpp::HowMuchLonger(productionRemaining)`
(line 3834), independently of the head. The no-argument overload (line 3796) reads
head progress. The server uses pinned prices, not a hardcoded Warrior cost.

The source estimate subtracts rounded-up materials tax, while actual
`ComputeMaterialsPaid` (line 1256) truncates with an epsilon. One shield at 20%
therefore produces one shield of work in execution, not the false stall from the
source getter. The candidate forecast uses the server's existing execution
allocation rather than replicating that discrepancy. The feature does not add
native economy inputs, modify queue/fiscal policy, or require a new rules pin.
