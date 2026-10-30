# Shared production replacement query, body and accepted edit evidence

## Source exclusion AI-048

Governor::FillEmptyBuildQueues clears nonempty robot queues on the first turn of war, then inserts a new choice. BuildQueue::Clear (bldque.cpp:362) deletes list nodes but does not apply the ordinary CityData::ChangeCurrentlyBuildingItem (2535/2656) category-switch production penalty. BuildUnit/InsertTail also do not apply it. That AI path can keep all prior shields across a category switch, unlike ordinary switching. AI-048 documents this excluded advantage. AI-012 also excludes destroying an old queue before validating a nonexistent replacement.

The supported replacement body uses ONLY the existing ordinary atomic edit command. Human and AI head-change production loss are identical; no private task restores shields. This does not change general production balance or certify the first-war controller as complete.

## Replacement is not append eligibility

Inspector::ProductionReplacementOptions prepares ONE new entry against an isolated cleared candidate queue. The ordinary append query remains unchanged. Old duplicates, full256 queues or invalid retained prefixes cannot be misinterpreted as replacement permission or rejection. Other cities, built/global effects, advances, population, goods and canonical rule prices still participate in the same ordinary validator. This is not a catalog promising arbitrary multi-entry edit legality.

The explicit private AIGateway::GovernorProductionReplacement query binds game/actor/rule/catalog/city/revision/turn from one canonical read. It rejects foreign/human/legacy/terminal/wrong-game/stale/queued-phase requests. ProductionEditsAuthorized shares the existing ordinary projection's phase rules without expanding legacy queued-view actions. InspectProductionReplacement compiles the pinned cached runtime but does not build unrelated whole-map coordinate/city inspection indexes. No new public DTO default or pin migration is introduced; query/work/engine state are not mutated.

PlanOwnedGovernorReplacement consumes the exact quote and emits an edit containing only the new canonical ItemID, never prices/effects/resources. Native selected item/kind and owner/quote/city/revision/pins/operation must agree. An unavailable/unknown replacement issues no destructive clear. The normal empty-queue adapter continues to skip existing queues.

## Exact actual insertion journal

Accepted ordinary edits now journal each NEW physical queue EntryID only AFTER every edit selection validates and the whole candidate commits. Retained/reordered rows and clear-only edits create no insertion debit. Invalid multi-item edits expose no accepted prefix; queued planning acceptance emits nothing, and a later invalid retained-entry trial does not leak insertion facts from a discarded candidate.

The optional operation field is omitted for old append receipts; explicit edit facts carry edit. Bounded actor-history SQL filtering/ordinal/page semantics are unchanged. Strict admission accepts only old omitted append or explicit edit semantics, not future operations. Typed governor requests retain a sparse exact selected replacement quote and immutable operation; an edit cannot credit an append request or vice versa. Only a matching actual command/item/kind/cost/position/EntryID/revision/operation receipt derives a desired-role debit once.

## Verification scope

Source-first missing API/field RED -> GREEN established query/evidence and adapter contracts. A runtime RED fixed source append-request matching that initially ignored the new edit operation; this was a Go integration bug, not an original CTP2 defect. Engine cases cover clear-candidate versus append duplicates/capacity/invalid old rows, ownership/phase authorization, no caller mutation/identity allocation, retained/new identities, rejected-prefix isolation, actual deferred edit failure and human/AI shared production loss.

An actual compiled cross-category building->Defense unit replacement starts with9 stored production. Normal append planning does not replace it. The supported native replacement emits one ordinary atomic edit, which leaves one actual U0 queue entry and0 stored production under the SAME human/AI rule. Rejected mechanics preserve the original queue/production/work; stale CAS cannot repeat the body. Canonical reload preserves the exact edit request, and the actual edit receipt decrements Defense5->4 once without debiting Air. An append-shaped fact cannot substitute.

Fresh isolated PostgreSQL TEMP-table acceptance executes an actual replacement, stores its real event JSONB, runs actor SQL and strictly admits the exact edit operation/cost/new EntryID. Prepending foreign edit canaries leaves actor bytes identical. The existing city-family/append/private-SSE suites stay green. Canonical array sorting required the SQL fixture to look up its own city by ID rather than assume slice0; that was a fixture correction, not a mechanics defect.

## Remaining full-controller scope

The subsequent [explicit-boundary first-war coordinator](retail-ai-first-war-build-pass.md) now coordinates native busy replacement and empty-city append with exact shared-demand outcome chronology. FirstTurnOfWar's actual diplomacy-duration/native-slot producer, clear-candidate economic/rank/full-cell/buildability frames, clear-only command-result history, cancellation/retention/cross-phase sequencing and activation remain open. New insertion evidence is not general production edit/removal/refund history. Independent original-binary verification remains deferred. The live heuristic policy remains unchanged.
