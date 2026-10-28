# Retail governor selection and unit-demand algorithms

`ai/retail/governor*.go` ports source-backed **algorithms**, not a complete running governor. They consume supplied public rules and authorized own-empire facts; they cannot read canonical state, issue orders, create resources or consume RNG. Existing game policy/pins remain unchanged. Viewer-fact production and ordinary-command orchestration still require separate integration/acceptance.

Reference root: `ctp2/ctp2_source_code/ctp2_code/`.

## Implemented source semantics

- `Governor::ComputeBestGovernment`: original ordered preference, enable/obsolete gates and inclusive city-limit threshold. No rank/cost heuristic replaces source order.
- `CtpAi::SetResearch`: ordered researchability, active stop-research agreement in partner ordinal order, exact chaotic/lawful/duration branch chronology and explicit absence instead of invalid/unavailable-final selection. Lawful duration 21 still reaches the source's generic >20 branch; a new 50-turn-only rule would not match the code. Inactive/barbarian slots do not require fabricated proposal arguments.
- `ComputeBestUnitType`: reverse unit-list scanning with player/city buildability; building and wonder lists scan forward. Wonder exclusion uses this actor's own construction information, not a hidden global opponent census.
- `ComputeBestMilitaryReadiness`: configured level only; its support-cost branch performs no actual adjustment in source. Missing/invalid configuration returns an error rather than an uninitialized level.
- `CtpAi::SpendGoldToRushBuy`: turns + ceil(1-threatRank*bonus), ascending priority/native ordinal, reserve truncation, exclude <=one-turn builds and **stop at the first unaffordable entry**. It does not skip ahead to cheap cities. Suggestions still need fresh quotes/ownership/budget validation per authoritative command.
- `ComputeDesiredUnits`: exact BUILD_UNIT_LIST ordinal, floating assignment truncation before support carry, missing-category carry, integer hunger division before floor, free-support handling, unit/queue-head counts, conventional shield-cost totals, settler city-limit maximum, special/freight desired counts and sea/air transport distinctions. Air transport fallback requires sea desired ==0, not <=0. Signed in-range deficits/thresholds remain signed.
- Garrison bookkeeping independently credits the same selected unit type to offense/defense/ranged lists, as source does. City completion and empire shortages are derived without changing authoritative units/cities.
- `GetNeededUnitType/GetNeededGarrisonUnitType`: original production-deficit weighting and role order, special-role strict production-ratio gates, coastal/human governor distinctions and same-category city fallback. Settlers use maximum, not desired, counts. Zero denominator handling preserves source comparison outcomes without evaluating 0/0.
- `GetMatchingSequence`: source metric precedence, inclusive top/bottom windows, priority ordering, last equal-priority match and last-record nonmatch fallback. DEFAULT is fallback-only; empty lists return no selection. The uninitialized/stale-rank/default paths are documented safety fixes, not new strategic weights.

## Build dispatch and population bounds

`ChooseNextBuild` now implements the original ordered sequence-element dispatch, including the separate AllUnits if and Garrison-owned else-if chain. Present-empty building/wonder lists remain distinct from absent lists; city-full gates are preserved, freight requires positive demand and continuous projects use explicit availability. The final defense fallback is validated rather than indexing or suggesting an unavailable type/full-city unit. These remain suggestions, not queue mutation.

Population rule matching uses first match and ANDs Top/Bottom (unlike build-sequence priority/OR semantics). Entertainer bounds preserve the source's initial happiness-to-int truncation and away-from-zero rounding. Food-worker radius selection preserves strict source food/population break conditions and partial-ring interpolation; empty/zero-food/infeasible cases return explicit availability rather than NaN, excess population or a guessed worker count. The actual multi-specialist assignment/benefit forecast body is still not implemented.

New missing-API RED preceded dispatch/population helpers (`/tmp/ctp-retail-ai-governor-{build,population}-red.log`); literal branch, present-empty, fallback, fractional happiness, equal-food-boundary and zero-food/population cases passed afterward. These are direct source-derived outcomes, not an independently executed retail trace.

## Slider search

`governor_sliders.go` ports NormalizeSliders, ComputeMinimumSliders, FitSlidersToCities and ordered ComputeBestSliders control flow. Delta is expectation minus actual setting; bounds therefore follow expectations, not a fixed delta [-2,2]. Resource repair, focused happiness repair, negative-sum production/gold/food order, source delta-only equality and minimum-changed/failed return chronology are retained. Last-success rollback copies the entire setting, correcting the source operator='s flag self-assignment.

The evaluator is an explicit read-only own-city forecast contract, memoized by actual delta triple. No probe applies commands or consumes actual food/treasury/RNG. This does not claim the complete economic forecast/TestSliderSettings body is implemented. In source, EatFood updates derived consumed/delta fields; it does not itself subtract stored food. The port must not confuse forecast cache updates with a separate real turn's consumption.

Loop convergence is checked rather than asserted. Negative-sum repair batches mathematically equivalent ordered increments, bounded by three dimensions even for hostile extreme expectations. A timed runtime RED reproduced the initial billion-step repair before batching/repeated-state detection fixed it (`/tmp/ctp-retail-ai-slider-balance-red.log`). Literal fit/minimum/best, rollback, flag, signed-boundary and cancellation cases preceded the API (`/tmp/ctp-retail-ai-governor-sliders-red.log`).

## Evidence and boundaries

The three new source fixtures preceded each API and produced missing-API compile RED: `/tmp/ctp-retail-ai-governor{-demand,-production,}-red.log`. Review then reproduced incorrect rejection of unused inactive/barbarian agreement arguments before fixing it (`/tmp/ctp-retail-ai-governor-inactive-agreement-red.log`). Tests contain literal support totals, desired/garrison counts, source role ordinals, integer/float rounding, thresholds, list outcomes, chronology, no-type/freight errors and same-list fallback expectations. Already-green review invariants were not sabotaged.

AI-003 and AI-012 record missing research/type/configuration and governor safety deviations. AI-001 additionally identifies hidden global extrema used by source own-city rank fallbacks; the future observer-relative rank producer must not copy that leak.

These fixtures are not authenticated vanilla coefficient goldens, an independent retail execution oracle, a complete governor, or a claim of turn-by-turn controller parity. Authoritative build-sequence command execution, complete economic slider forecasting, multi-specialist population assignment, roads/public works, goods trade, endgame, full strategic-state orchestration and durable command integration remain unchecked in [the full rewrite status](../plans/checklists/retail-ai-rewrite.md).
