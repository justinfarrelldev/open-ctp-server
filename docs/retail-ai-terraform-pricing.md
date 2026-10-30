# Shared observed terraform price and time

`PlanOwnedPublicWorks` previously left terraform proposals unknown because an improvement's base public-works cost is not necessarily its actual ordinary price. The engine and viewer each duplicated the same terrain-remove + terrain-add formula. `rules.ResolveTerrainImprovement` now owns that ONE pure calculation; ordinary execution, action projection and the owner AI bridge call it.

## Semantics and safety

Non-terraform records retain their base definition. For terraform, both admitted source/destination terrain records and positive transform materials/times override the base: cost=remove materials+add materials and turns=remove time+add time. The established ordinary base fallback remains unchanged when a record or positive transform metadata is explicitly absent in the complete catalog. Checked integer addition rejects overflow instead of certifying a wrapped cheap price or duration. Execution/viewer callers fail closed with an invalid non-buildable cost/time, and the AI returns an error. No valid pinned price or legacy resource rule changes.

The controller resolves prices from CURRENT observed candidate cells and the same pinned public terrain table. Missing projection movement data, missing/stale/empty source terrain facts remain unknown; a missing observed terrain is not an explicit catalog fallback. Storage is sparse by requested terraform cells, not another full-map index. The resulting proposal still requires exact current advertised unitless ordinary action, pinned policy/reserve, actual owner materials and the strict spending prefix. No price, time, effects or resources are written into the command payload.

This shares existing ORDINARY mechanics; it does not assert that all terrain-improvement/import/gameplay formulas are independently verified original retail behavior or implement native candidate producers/retained execution.

## Actual acceptance

A compiled original public-works policy sees a terraform definition with base cost1/time1. Current observed TERRAIN_DEAD has remove cost8/time2; target TERRAIN_GRASS has add cost7/time3. With actual materials17/reserve1, the owner plan reserves15, not1. The actual normal build-improvement command debits17->2 and creates the own construction overlay with target TERRAIN_GRASS/remaining5; canonical reload preserves both. Ordinary rejected/missing/stale facts remain guarded by the existing bridge tests.

The first actual fixture used unrecognized bare `dead`/`grass` canonical terrain IDs; it was corrected to explicitly admitted TERRAIN_ names rather than weakening canonical terrain validation. A separate runtime RED caught empty observed source terrain being interpreted as a catalog fallback; the Go bridge was fixed to keep it unknown. These are fixture/Go-port issues, not original CTP2 defects.

Pure tests cover exact8+7/2+3 arithmetic, no mutation, explicit missing-record fallback and material/time overflow. Existing ordinary terraform, viewer action, authority/privacy and native policy tests remain green after deduplication. RED logs: `/tmp/ctp-retail-ai-terraform-price-red.log` (missing shared API), `...-owned-terraform-red.log` (unsupported bridge acceptance), `...-terraform-terrain-red.log` (runtime missing-terrain inference). GREEN/review: `...-terraform-price-green.log`, `...-terraform-price-review.log`.

## Remaining scope

This closes the current shared terrain-specific cost/time bridge, not whole roads/public-works behavior. Native observed averages/ranks, improvement DB/effect/class/CanCreate producers, city/source path chronology, retained command/result/budget reservations, global phase reconciliation and activated complete AI remain open. No historical action is inferred from a proposed command. Independent original-binary verification remains deferred.
