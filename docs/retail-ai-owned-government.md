# Actual owned government preference and city-limit producer

## Native policy, not ordinary authority

`Governor::ComputeBestGovernment` (governor.cpp:195+) visits the active strategy's ordered Government array. It skips missing enabling advances, obsolete governments and thresholds below the OWN city count, and returns the FIRST suitable record. It does not maximize rank/yield bonuses. `OriginalAIProgram` already implements the source Government overlay prefix-replacement/retained-tail behavior; the new immutable `OriginalGovernmentPolicy` preserves it and binds catalog provenance.

`Player::SetGovernmentType` (Player.cpp:8232+) checks the enabling advance, not these AI-only preference filters. The bridge therefore does NOT impose obsolete/city-limit restrictions on ordinary human/AI government commands. A test proves a manually requested obsolete government remains ordinarily legal while the source AI preference skips it. Ordinary transition/anarchy/RNG parity remains a separate unfinished concern; this increment uses existing shared command mechanics, not a claim of complete original government lifecycle.

The source setter also accepts type==NumRecords through its `type > NumRecords` guard before dereferencing the DB. This off-by-one is documented as AI-052 and excluded by the existing Go typed found-record lookup—no numeric record-zero/one-past fallback is introduced.

## Explicit native facts

Optional `RuntimeGovernmentEligibility` carries a version and COMPLETE ordered obsolete-advance array. New retail projection derives it from raw source Government fields; old pins omit it and remain unknown. Closed decoding rejects missing/null/duplicate/unknown metadata; compilation validates version, finite source counter bounds, obsolete IDs/references and unique entries. Returned cached profiles own their slices.

`PlanOwnedGovernment` consumes current own advances, current own city membership and the pinned government definitions. Missing owner contract/research/current government or relevant native metadata stays unknown. A known missing enabling advance can skip a candidate without inventing its obsolete list. Whole reference closure is checked, but native evaluation STOPS at the first known suitable government: an unknown unread later getter cannot suppress a known choice. No unknown current government is guessed as index0 or a first-record default.

A change requires the exact currently advertised ordinary government action, matching actor/record/body; payloads are independently copied and closed-decoded. Matching current government returns a known no-command result. Missing advertisement is unknown, not successful change. `ObserveOwnedGovernmentCityLimit` separately returns the actual current government's native TooManyCitiesThreshold only with explicit metadata/current identity; it does not derive a limit from city count or silently reconstruct old state.

## Actual acceptance

An original preference order LOCKED/SMALL/OLD/FIRST/TIE is composed with a prefix overlay that retains the source tail. Actual own facts reject LOCKED's missing advance, SMALL's threshold0 against one city, and OLD's known obsolete advance. FIRST/threshold1 wins on equality before TIE, without rank optimization. The selected ordinary command changes the actual government and canonical restart recognizes FIRST without another command; the current city-limit producer returns1. An invalid enabling-advance command rejects; a manual OLD adoption remains ordinarily legal, proving AI preference did not become shared authority.

Review tests cover foreign city/queue/unit byte noninterference, own threshold equality/too-large cohort suitability, owned policy order, missing/old profile/current/advertisement knowledge, foreign policy, and unread later getter chronology. The initial all-facts implementation evaluated a later unneeded profile; `/tmp/ctp-retail-ai-government-chronology-red.log` exposed that Go-port bug and the source-first-success behavior was restored. This is not attributed to original CTP2.

Other RED logs: `/tmp/ctp-retail-ai-government-profile-red.log`, `...-government-owner-red.log` (missing APIs). GREEN/review logs: `...-government-profile-green.log`, `...-government-owner-green.log`, `...-government-owner-review.log`, `...-government-review.log`.

## Remaining full-AI scope

Persistent active/previous strategy and exact early-government/tax/research/new-strategy phase cadence, known new-game government initialization, ordinary original anarchy/RNG lifecycle, complete economic/production forecasts, full city pass reconciliation and activated complete retail controller remain open. This implements actual government preference/current-limit facts and an ordinary command bridge, not the complete governor or whole-game parity. Independent original-binary verification remains deferred.
