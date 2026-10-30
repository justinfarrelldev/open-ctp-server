# Source road, tile-improvement and public-works policy

## Source algorithm coverage

The Go-only kernels port `Governor::GetBestFoodProdGoldImprovement`, `FindBestTileImprovement`, `ComputeRoadPriorities`, `AddRoadPriority` and the selection/spending portion of `PlaceTileImprovements` (governor.cpp:932–1480):

- Existing terrain-effect bonuses establish independent food/production/gold floors, including auxiliary road/detector/structure bonuses. Only non-auxiliary existing classes restrict candidate replacement classes. Candidates use forward DB order and strict greater-than, so the first tie survives. City centers have no resource-improvement choice; no-effect records are explicit absence.
- Food (.2 and production<1), production (.2), commerce (.4), dead9999 and barren-terrain terraform branches preserve native ordering, getters, .2/.8 comparisons and bonuses. Commerce deliberately uses the source production bonus—there is no invented gold-bonus field. Missing preferred improvement returns no choice immediately, never falls through or evaluates irrelevant overflowing utility.
- Road neighbor selection compares checked supplied squared distances in the SAME units and keeps first source-order ties (AI-017). It does not square the current squared minimum again. Fractional double threat ranks remain fractional. `Path::Start/Next/IsEnd` (Path.cpp:151+) proves only interior path points are emitted, excluding both city endpoints. These goals are explicitly UNCOSTED, not implicitly free proposals.
- Bounded top-K selection uses a worst-first heap and sorts only the retained evaluation prefix. It clamps positive MaxEval to queue size and safely handles zero/empty/end ranges. Costs accumulate only while `spent+cost < materials-reserve`; the FIRST unaffordable goal stops, without skipping to a cheaper tail. Duplicate tile/improvement proposals are not silently deduplicated. Numeric overflow, nonfinite utility, negative cost/reserve/evaluation bounds and cancellation reject.

`TiGoal::operator>` compares utility only, leaving native `std::partial_sort` equal-key order library-dependent. This port explicitly resolves those otherwise unspecified ties by source birth ordinal, not lexical tile/record IDs. This is a declared portable deterministic tie choice, NOT independently certified retail ordering. The unsafe vector endpoint and signed index paths are documented/excluded as AI-051.

## Immutable original data binding

`CompileOriginalPublicWorksPolicy` binds active effective-strategy provenance and exact presence/value semantics for RoadUtilityBonus, ImproveGrowthBonus, ImproveSmallCityGrowthBonus, ImproveProductionBonus, ImproveLargeCityProductionBonus, ImproveGoodBonus, PublicWorksReserve and MaxEvalTileImprovements. Explicit zero overlays remain zero; missing getters, foreign effective records and unsafe negative budget/index policy reject. Returned scalar policy values are owned/immutable. Integer getters retain signed32 admission before safe-range checks.

## Actual ordinary command bridge

`PlanOwnedPublicWorks` uses actual current owner public-works materials and the compiled reserve/evaluation policy. Its input is uncosted authorized proposals, not a caller price/effect payload. For supported NON-terraform records it derives the exact pinned ordinary PublicWorksCost (the engine has no terrain-dependent cost override for those records), then requires the selected cell's current observation and exact currently advertised UNIT-LESS ordinary action from an owned city. Payloads are copied independently and contain only ordinary tile/improvement identity.

An unadvertised action is UNKNOWN, not false eligibility or successful completion. The current viewer action producer advertises only one eligible improvement per cell, so it is not a complete native improvement catalog. Terraform's shared cost can depend on BOTH terrain records. This increment initially left it unsupported; the subsequent [shared terraform pricing bridge](retail-ai-terraform-pricing.md) now resolves actual cost/time from current observations and the pinned public terrain table through the SAME helper used by ordinary execution and viewer actions, without certifying the base record as exact. Missing budget/contract/current cells and foreign policy reject or remain unknown as appropriate. A strict budget stop is independently known without requiring unused map/action facts.

This is a read-only SNAPSHOT plan. It is not a retained city/tile phase, cursor, resource debit, receipt or permission to replay stale commands. A controller must reconcile/reobserve after real commands and must not treat issuance as acceptance. The full phase, native candidate producers and activation remain unfinished; the current ordinary terraform price bridge is now separately implemented as above.

## Actual acceptance

A compiled original policy with material reserve1/MaxEval2 sees actual owner materials11 and source-utility proposals ROAD3/cost4, FARM2/cost6 and MINE1/cost1. Strict available10 accepts only ROAD: 4+6==10 fails and the cheap tail is not skipped into. The emitted ordinary action has no price/utility/effect override. An invalid body leaves state unchanged; the actual normal body spends11->7, creates the own ROAD construction overlay and survives canonical reload. Missing facts, foreign policy, unadvertised actions, stale cells, unsupported terraform price and payload aliasing are tested.

The fixture initially placed all three improvement types on the same terrain; the real viewer correctly advertised only its first eligible type, so the ROAD proposal remained unknown. The fixture was corrected with explicit distinct allowed terrain records, not by weakening the advertised-action gate. An initial nonexistent Mountain constant was corrected to the explicitly pinned custom terrain ID. These are fixture errors, not original game bugs.

Literal tests cover all source utility branches, best-type floors/class/ties, road9 versus16/first tie and .25*100=25, endpoints, strict budget equality/first-stop, duplicate proposals, no mutation, zero/negative/empty/end bounds and overflow. A mathematical stable-sort source-contract oracle covers81 utility vectors, evaluation bounds0..6 and budgets0..8; it is NOT original-binary evidence. Allocation checks with100 versus100000 candidates prove top-K4 memory does not grow with the entire candidate population.

RED logs: `/tmp/ctp-retail-ai-public-works-red.log`, `...-public-works-binding-red.log`, `...-owned-public-works-red.log` are missing-API REDs. `...-public-works-branch-red.log` is a runtime Go-port chronology defect (overflow evaluated despite missing preferred type), fixed without attributing it to original CTP2. GREEN/review logs share these prefixes; final source review is `...-public-works-review.log`.

## Knowledge and remaining scope

Supplied ranks, terrain ratios, continents, paths, native improvement DB/class/effect facts and CanCreate facts must come from authorized producers. Hidden global World average yields, terrain/connectivity or foreign army scans are NOT permitted (AI-001). Nonfinite/unknown ratios cannot be defaulted to zero. This increment does not claim complete live rank/average/path/improvement producers or native city-cohort iteration. Full economic forecasts, roads/public-works persistent orchestration, trade/endgame, complete retail activation and whole-game parity remain open. Independent original-binary verification remains deferred.
