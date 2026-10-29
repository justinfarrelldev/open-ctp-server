# Exact native effective city defender bonus

Source: `buildingutil.cpp:buildingutil_GetDefendersBonus` sums native optional DefendersPercent doubles in database order; `CityData::GetDefendersBonus` multiplies by the current government's DefenseCoef. Rounded combat-defense percentages are NOT an exact input for this calculation.

## Pins and admission

`RuntimeProduction.OriginalDefense` stores versioned original building ordinal and exact double, including known zero for an absent optional getter. `RuntimeGovernmentDefinition.OriginalDefense` marks native presence/version of the ALREADY exact public DefenseCoef, avoiding a second conflicting coefficient. The retail loader only admits the government marker if its source field exists. Missing legacy profiles remain nil/omitted; existing saved rule bytes/hashes are not migrated. Unknown versions, nonfinite values, invalid kinds/ordinals and ordinal collisions fail closed. Reflective clone/schema-ownership gates preserve profile ownership.

`rules.OriginalCityDefenderBonus` validates the supplied effective-building set, orders owned small profile copies by original ordinal (not production-ID/caller order), retains sequential native double addition and checks sum/product overflow. Dynamic validated IDs/slices do not reproduce unsigned bit-shift/fixed building-mask hazards. Missing metadata is unknown, not a default coefficient or reverse conversion from gameplay percentages.

## Actual owner fact and command consumption

`Inspector.CityDefenderBonus` gates owner identity FIRST, uses the actual nation's selected government and current effective direct OR wonder-granted buildings, deduplicates grants and respects active/obsolete/destroyed state. It returns no foreign/missing/unsupported fact; no government0 fallback. An explicit known0 remains a pointer. `CityProjection.DefenderBonus` is owner-only and absent on legacy/foreign/stale views; it is not written into fog/canonical city state.

`OwnedGoalMovementPlanner` copies the actual current projected bonus and uses it with actual own army facts. A provided cache bonus contradicting the current native owner fact is rejected. Source current/needed garrison observations are still explicitly cohort/revision bound; no new independently mutable resource authority is introduced.

## RED → GREEN → review evidence

Missing API/field REDs `/tmp/ctp-retail-ai-city-defense-red.log`, `...-city-defense-inspection-red.log`, `...-city-defense-projection-red.log`; GREEN/review `...-city-defense-green.log`, `...-city-defense-inspection-green.log`, `...-city-defense-projection-green.log`, `...-city-defense-review.log`.

Genuine runtime consumption RED `...-city-defense-consumption-red.log` found that movement still required/used the cached bonus instead of the actual newly produced fact; it now consumes the owned snapshot and rejects contradiction. The inspector fixture initially omitted required unit records; that fixture closure error is not a production bug.

Literal fractions .125+.3333333333333333 times1.5 produce .6875; direct+granted duplication counts once, destroyed/obsolete grants disappear, known0 versus missing native/government data stays distinct. Ordered doubles1e16 +1 −1e16 must yield0 rather than caller-order1. Strict profile/cache-clone/legacy JSON, visible/hidden foreign private noninterference and caller mutation are covered. Opt-in selected installation source literals: CITY_WALLS DefendersPercent15, COMMUNISM coefficient1.25 →18.75; this is selected-data evidence, not vendor authenticity or independent behavior certification.

The real compiled-rule projector→garrison guard→ordinary move/rejected+stale CAS/restart scenario now has an ACTUAL pinned WALL bonus5 and current government coefficient1. No test-only bonus is supplied: the owner projection produces5, the guard leaves actual reserve2/26 and canonical restart preserves the accepted proposal.

Actual current/needed/slave/observed-threat/active-policy cache [production is now implemented](retail-ai-owned-garrisons.md). Complete production cache phase/cadence, full rally/goal/scheduler/controller integration, complete-game/replay/huge-map acceptance remain unfinished. The live heuristic is not activated as a retail replacement; independent executable verification remains deferred.
