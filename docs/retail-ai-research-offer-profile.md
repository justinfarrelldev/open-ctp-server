# Explicit ordinary native research-offer contract

The native offering state transition belongs to shared mechanics, not mutable AI authority. `ResetResearchOffers` and its unchanged chronology/deletion/RNG tests now live in `internal/gameplay/rules/research_offers*.go`. This avoids making the engine depend on the AI package when actual canonical cache lifecycle is implemented. No production caller depended on the previous internal AI/retail location.

## Admitted metadata

Optional `RuntimeRules.ResearchOffers` carries `RuntimeResearchOfferPolicy` with exact version `ctp2-source-default-research-offers-v1` and REQUIRED `minimum_choices`, including explicit0. The version contracts DEFAULT `CanPlayerHaveAdvance=true`, not arbitrary SLIC callbacks. `SlicEngine::CallMod` (SlicEngine.cpp:2898+) returns the supplied true default when no handler/segment exists; custom handler knowledge is not inferred from an unrelated constant. Consequently retail projection captures the constant but does NOT silently activate this profile. Explicit verified configuration/new-game activation remains required.

`ADVANCE_CHOICES_MIN` is now captured as an optional pointer in the retail constants parser and runtime projection, preserving missing vs0 vs4 and independent ownership. The released Const.txt literal is4. `ADVANCE_CHOICES_MAX` belongs to a disabled `#if 0` selection algorithm in Advances.cpp and is not invented as an active gate.

Profile admission requires the exact captured minimum, supported native RNG policy, and a COMPLETE unique1-based SourceIndex permutation of the current advance DB. Existing retail projection already retains these SourceIndex values; canonical ID sorting must not become original DB order. `OriginalResearchAdvanceOrder` restores the exact ordinal sequence with independently owned prerequisite slices. Missing/duplicate/out-of-range ordinals, missing/differing minimum, unsupported version/RNG, null/missing/unknown/duplicate profile fields reject. Nil profiles leave old prerequisite-based research unchanged and cannot supply known native cache facts.

## RED/GREEN/refactor/review

New profile APIs began RED; native-RNG binding has a runtime RED regression. Literal constant parser tests distinguish omission/0/4. Original order Z/A survives canonical A/Z sorting. Exact zero-profile round trips and cached constant/profile value ownership are verified; old pins with no native metadata remain compilable/unmigrated. The first duplicate-ordinal fixture accidentally reassigned a canonical-sorted element its existing ordinal; fixed by duplicating the CURRENT other element's ordinal. That was a fixture error, not a production or original CTP2 bug.

All previous native offering tests remain in the common layer, including safe rank selection, exact RNG bounds, prerequisite/cutoff/double-aging chronology,65,536-record wide histogram, cancellation/error isolation and aggregate work bounds. AI-053 exclusions are unchanged.

Logs `/tmp/ctp-retail-ai-research-offer-profile-{red,green,rng-red,review,all-tests,race,vet,commit}.log`.

## Not yet activated

The actual explicit canonical cache constructor/discovery/global RNG/owner observation is now implemented ([cache evidence](retail-ai-native-research-cache.md)); the profile itself still does not autoactivate. New-game source player/constructor order, complete new-game activation/interleaving, full native goal search and stop-research agreement/SetResearch preference/phase/controller wiring remain unfinished. Merely importing the new constant cannot migrate an old save, establish missing histories or certify default callback absence. Independent original-binary verification remains deferred.
