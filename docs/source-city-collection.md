# Source resource collection for fresh retail games

A fresh retail pin includes `ctp2-source-city-terrain-collection-v1` when its
`citysize0.txt` supplies `MaxWorkers` for every row. The pin includes the file
hash and the thresholds in physical size-row order. The released thresholds
are 0, 6, 18, 32, 46, 60, 60. A custom table with no worker fields does not
select this policy; a partial table is an import error. No stored pin is
changed, and collection does not select native events, native economy, or the
separate shared population forecast profile.

- `CityData::GetFullAndPartialRadii` / `CollectResources` choose full and
  partial radii by terrain-worker count. Only tiles actually influenced by
  this city contribute, on the configured server topology. Sum full and
  partial rings separately, then add `ceil(partial yield × utilization)`.
  Slaves count once as workers, not again after radius selection (AI-065).
  Specialist assignment cannot create or remove reserved slaves.
- `Cell::Get{Food,Shields,Gold}Produced` uses terrain base, additive city
  center, rivers and completed improvements. The result feeds the existing
  shared compatibility modifiers and economic reports, not a new fiscal
  model. Source `ComputeGrossProduction` modifier order/coefficients outside
  terrain collection are not replaced by this profile.
- `CityData::Initialize` starts with the center good only. Subsequent
  `CollectResources` uses the `CityInfluenceIterator` square independently of
  partial yield utilization, even at zero utilization. `City.Goods` lists
  sorted distinct commodities; it is not a native resource-count ledger.
- `Player::BeginTurnProduction` / `CityData::PayFederalProduction` deduct
  support before splitting materials (public works) and build production.
  Selected compatibility execution and current production estimates share
  this order, using the existing rounded readiness bill, franchise credit,
  bounded city shares and integer public-works allocation. The owner report's
  standalone readiness metric and pre-support production keep their current
  meaning. Unit disbanding remains an annual legacy operation; the estimate
  reserves at most the current production budget and does not predict future
  unit losses or changes from other city builds. No queue-edit or empty-queue
  stock policy is changed.

Engine tests cover real founding claims, 75 shields from three workers with
no manual worked tiles, overlap rounding (68), slaves and specialists, actual
river and completed-improvement contributions (78), and owner-begin support
and materials (75 − 11 support → 12 materials and 52 stock). These are local
rules and aggregate-engine tests, not raw skew `MapPoint` parity, native event
proof, AI integration, or HTTP/SQL/replay or throughput certification.
