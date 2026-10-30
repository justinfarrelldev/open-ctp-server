# Pinned research preference and versioned ordinary research commands

## Source policy binding

`CtpAi::SetResearch` (ctpai.cpp:2588–2668) follows the current strategy's Research pointer to an ordered AdvanceList and reads the ACTUAL `Advances::CanResearch` cache. `OriginalResearchPolicy` now binds that exact pointer/list order and source personality bit predicates to catalog/effective-strategy provenance. Overlaying the Research pointer changes the chosen list, not its ordering. Missing pointer/empty list is safe source no-change, not record0 or an invalid final advance (AI-003).

`SelectOriginalResearch` composes the existing source stop-agreement kernel with that immutable list/personality; callers cannot substitute Chaotic/Lawful traits. Go supplied-fact fixtures retain exact source else-if duration thresholds: Chaotic may select despite a stop; Lawful's >50 branch still falls through to generic >20 when not matched. Duration20 blocks,21 permits even Lawful. These composition tests do NOT certify an actual stop-agreement producer.

## Actual observer-backed partial knowledge

`PlanOwnedResearch` reads only actual owner `ResearchProjection.NativeOffers` and pinned advance SourceIndex identity. Manual Available/prerequisite facts and cheap-tech costs are NOT native offered facts. Missing native cache stays unknown. Unsupported/duplicate/missing ordinal bindings or foreign policy reject. Full source list reference closure must match the pinned DB.

For a Chaotic source personality, the first offered list preference is independently decidable regardless of unknown stop agreements: the native stop branch would choose it whether stopped or not. A known empty/missing list or no offered list item also needs no stop knowledge and never emits an invented science-tax-zero command. Other personalities use the now-implemented actual own stop matrix after an explicit ordinary baseline ([stop evidence](retail-ai-research-stop-agreements.md)); missing history remains UNKNOWN/StopsRequired and conflicting native partner order remains UNKNOWN/PartnerOrderRequired. Missing unsupported diplomatic state is NOT a known empty matrix. No broad research/controller completion is claimed from this branch-specific bridge.

An actual change uses only the exact advertised ordinary actor/advance/closed body, copies payload bytes and skips an already-current preference. Foreign units/cities, manual options and costs do not compete with the source choice. This is a snapshot proposal bridge, not a private research authority, persisted phase callback or activated replacement controller.

## New ordinary command contract (old pins unchanged)

Source `Player::SetResearching`/StartResearching (Player.cpp:4147–4193) and `Advances::SetResearching` (Advances.cpp:1036+) change the target without clearing the accumulated science pool or pending research goal. Source human/network calls check the cached offered mask; the robot type can bypass that guard. Do NOT reproduce a controller-type permission advantage (AI-055).

The existing server manual command reset progress/cleared the goal and its viewer suppressed retargets while any target existed. That is a source-versus-prior-server semantic difference, NOT an original CTP2 defect. Separate optional `RuntimeRules.ResearchCommandsVersion="ctp2-source-research-commands-v1"` now enables shared human/AI offered-mask permission, accumulated pool/goal preservation and valid ordinary retarget advertisements. It requires the admitted native offering profile; absent cache cannot turn fresh prerequisites into permission. Native goal selections also preserve accumulated science under this command contract. Older pins, including the earlier cache-only profile without this independent version, keep their previous manual loss/goal-clear/advertisement semantics. Retail import does NOT silently activate either profile.

`RulesProjection` exposes the pinned command version. Under it, ordinary Available/retarget actions are the actual offered set excluding the current target, with no hidden/controller work. Cache-only old profiles still expose the previously supported manual prerequisite options separately from NativeOffers. AI selection and ordinary shared permission therefore agree without granting extra authority.

## Actual tests and review

- Actual fresh shared native-cache minimum2, source DB order A/Z, source strategy preference Z/A, costs1/99: Chaotic policy selects expensive FIRST Z, not cheap A. Actual ordinary research command/canonical restart recognizes Z without repeat or RNG draw.
- Immutable list-pointer overlays/owned slices/pinned personalities and duration20/21/50/51 boundaries pass; missing actual stops for Lawful remains unknown. All-zero actual mask is known no-choice with no tax command.
- Actual shared human AND AI commands reject unoffered A, preserve science/goal on offered selections, preserve the pool when retargeting to a DIFFERENT offered leaf and on native goal-route change. Older command-version omission retains reset/goal-clear behavior.
- Wrong/missing profile/version, absent actor cache, missing contract/research/advertisement, corrupt ordinals/body/foreign policy, foreign byte noninterference, manual Available versus native mask, returned-payload ownership and missing-list no-default pass.

Initial test setup removed units but retained their army, then tried to use an old turn12/revision1 fixture as a fresh constructor. Those were fixture errors corrected by retaining a valid roster and explicitly constructing turn1/revision0/event0 state, never relaxing production admission. The original GREEN attempt then exposed the real missing ordinary retarget advertisement, leading to the source-reviewed separately versioned shared command contract above. Logs `/tmp/ctp-retail-ai-research-{policy-red,policy-green,policy-review,commands-red,commands-green,policy-all-tests,policy-race,policy-vet,policy-commit}.log`.

## Remaining full-AI work

Actual ordinary stop proposal/acceptance/end/clock/current own matrix and non-chaotic positively known choice paths are now implemented ([stop evidence](retail-ai-research-stop-agreements.md)). Actual fresh political player indices now resolve known partner order ([identity evidence](retail-ai-native-player-indices.md)); unknown old/partial identity still cannot be guessed. [Typed shared DB goal aliases/prepared owner choices](retail-ai-research-goal-aliases.md) are now implemented separately. Remaining full source constructor interleaving/activation, retained active/previous strategies and source early government/PW/science/research-before-new-strategy controller cadence remain open. Neither snapshot proposals nor supplied stop fixtures establish those requirements. Independent original-binary verification is deferred.
