# Actual directional research-stop agreements and observer research policy

## Native source contract

`AgreementMatrix::SetAgreement` (agreementmatrix.cpp:167–279) stores an accepted OFFER in sender->receiver/OFFER and its reciprocal REQUEST slot. Thus an OFFER binds the SENDER's research; a REQUEST binds the RECEIVER's research. One accepted directional promise does not restrict both players. The matrix retains the latest entry per direction; accepting a replacement resets its actual start date/advance, not the independent opposite promise.

`CtpAi::SetResearch` looks up own OFFER slots, considers only start!=-1/end==-1 and uses currentRound-start. `GetAgreementDuration` (152+) and Agreement start/end fields narrow dates/durations to sint16; the Go producer preserves checked wide nonnegative actual round arithmetic (AI-025 exclusion), never +1 or fabricated legacy dates.

`BreakAgreements` (360–393) cancels peace/trade/research-pact/military/alliance treaties, NOT research-stop promises. War therefore does not automatically cancel these records. `CancelAgreement` (337–357) visits BOTH directional slots. That routine also unconditionally overwrites an already ended row's end date: AI-056 excludes that history rewrite by retaining the first actual observed end and never creating rows/dates for absent slots.

## Explicit ordinary authority/baseline

Optional immutable `RuntimeRules.ResearchStopsVersion="ctp2-source-research-stop-agreements-v1"` admits this protocol. Optional canonical `State.ResearchStopsVersion` establishes an explicit EMPTY matrix only through `InitializeResearchStops` at a fresh revision/event0/turn1/no-proposal baseline. Old or uninitialized state remains UNKNOWN even when the pin supports the protocol; it cannot submit new stop terms or be treated as no agreements. No controller owns mutable agreement authority or can activate history through a bookkeeping command.

Shared ordinary `propose-agreement` supports `offer-stop-research`/`request-stop-research` with exact required pinned `advance_id`. Missing/unsupported terms, non-stop unused advance terms, barbarian/self/invalid endpoints, no contact and unknown baseline reject atomically. Proposal alone establishes no promise. Existing recipient-only ordinary response creates the directional actual matrix row ONLY on acceptance. Rejection removes a pending proposal without credit. Trade/peace/union mechanics remain independent; stop acceptance does not overwrite the relationship treaty/trade state.

The authenticated generic HTTP command registry now admits exact proposal advance terms and the closed cancellation route, preserving server-derived actor identity. The first fresh full-repository gate caught an unregistered advertised cancel route; the HTTP contract/term/actor-injection RED was fixed, not attributed to original CTP2. Shared `cancel-research-stop` cancels actual active promises in both source directions and records current turn once. Viewer ordinary cancellation is advertised only for an active own bilateral promise. Proposal/response event transport retains its normal bounded private projection; live event projection exposes no raw term payload. Native proposal-choice/advance-query advertisement and full counterproposal/threat orchestration remain unfinished rather than invented from this body.

Canonical `ResearchStopAgreement` metadata is closed/versioned and requires all identity/advance/date fields, including an explicit nullable ended_turn (null means active). Missing/null start/unknown/duplicate metadata cannot become round0/no promise. Pin/baseline/advance closure, relation endpoints, at-most-one slot per researcher, nonbarbarian identities, nonfuture proposal/start/end dates and end>=start validate on load/ordinary commands. Snapshot/normalization ownership includes nested end pointers. No RNG/resources/extra actor IDs are used by these agreement bodies.

## Actual actor observation and source policy

`Inspector.OwnResearchStops` returns a COMPLETE current own matrix only after the explicit baseline. It includes only bilateral rows involving the viewer, including a counterpart's promise TO that viewer; those opposite rows are not restrictions on the viewer. Foreign-foreign terms/counts/dates never enter. Version/player/revision/turn bind the owner DTO. Missing baseline cannot create a known empty observation, and canceled rows remain positive historical end evidence.

`PlanOwnedResearch` now consumes that actual projection for non-chaotic personalities. An empty known matrix resolves a positive source choice; accepted own promises suppress listed advances through the exact common `ResearchStopBlocks` else-if predicate. No active matching row means unrestricted. Counterpart promises and ended rows do not constrain the actor. Unknown/malformed/stale/foreign/root-unbound observations do not become empty history.

Actual native political partner indices are now assigned/persisted at fresh ordinary construction and projected with pin provenance ([identity evidence](retail-ai-native-player-indices.md)); known indices select the lowest actual source partner first. Exact native ordering remains unavailable only for old/partial missing identities. The observer therefore compares ALL possible first matching stop predicates without inventing partner ordinals or sorting IDs. If all candidate rows permit, or all block, the source result is independently known. Conflicting short/long durations return UNKNOWN/PartnerOrderRequired; the complete native player-identity/slot producer remains open. Chaotic and no-choice branches continue to avoid irrelevant stop-history dependencies.

## Go RED/GREEN/refactor/actual acceptance

- Actual ordinary offer/request/propose/recipient acceptance establishes correct researcher/partner/advance/start with acceptance duration0; no early planning credit.
- Actual accepted war preserves promises; real year completion gives duration1; cancellation records an end, canonical restart and a LATER repeated cancel retain the first end.
- Both directional promises coexist, cancel together, and reaccepting one direction with another advance/start affects only that direction.
- Actual shared source cache + COMPLETE empty stop baseline lets Lawful choose Z. Unaccepted proposal does not restrict. Accepted own offer to stop Z at duration0 selects current A. Twenty-one REAL ordinary year completions retain exact source semantics: duration20 blocks Z with no alternative, duration21 permits Z even for Lawful (generic >20 fallthrough), then canonical restart yields the same choice.
- Owner projection/cancel advertisement, foreign-private term/date byte noninterference and owned data survive source snapshot mutation. Closed metadata, future/foreign/duplicate/unbound dates/slots, old baseline and malformed terms reject without mutating caller state.
- Supplied multi-partner observations prove all-permit/all-block order independence and conflicting UNKNOWN without fabricated native slot1. Root-policy binding has a runtime RED regression. Those supplied ordering cases are not claimed actual original-binary or native player-slot evidence.

Logs `/tmp/ctp-retail-ai-research-stops-{red,green,review,policy-red,policy-green,profile-red,http-contract-red,http-red,http-green,all-tests,race,vet,commit}.log`.

## Remaining whole-controller scope

Native player slot identity/known first-partner order is now implemented ([identity evidence](retail-ai-native-player-indices.md)); missing old identity stays unknown. Complete new-game source activation/interleaving, all original proposal/counterproposal/threat/reaction motives and callback/event histories, and persistent government/PW/science/research/strategy phase graph remain unfinished. This completes these ordinary stop agreement bodies/current actor facts and their positively known research-policy paths, not the full diplomatic/controller checklist. Independent original-binary verification remains deferred.
