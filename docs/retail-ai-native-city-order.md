# Observed native owned-city list order

## Source contract

`Player::AddCityReferenceToPlayer` appends through m_all_cities->Insert (Player.cpp:1610). `RemoveCityReferenceFromPlayer` calls DelIndex (1735); the shared DynamicArray implementation (robot/aibackdoor/dynarr.h:476) shifts survivors, not swap-deletes. A captured city is appended to the acquiring player's list. `Governor::FillEmptyBuildQueues` visits that list forward, sharing demand across its choices. Lexically sorted server snapshots cannot substitute for this chronology.

An optional `ctp2-source-owned-city-list-v1` contract now accompanies settlement/owned-city event memory. `BeginOrderedSettlementCityHistory` establishes order ONLY from a genuinely empty observed own roster. It does not guess native order from an existing nonempty snapshot or silently migrate old saves. The legacy constructor/replay/bytes retain omitted order metadata and the getter reports unknown order.

## Exact replay and consumers

The same actor-filtered, immutable-pin-bound city pages now append Created/Captured, stably delete Lost, and retain position for PopulationChanged. Loss followed by reacquisition appends a new final slot. The current live membership is validated against settlement city state and, at a complete current frontier, the full own snapshot. Foreign cities never enter this roster.

`ObservedNativeCityOrder` returns an owned slice only after current exact history/snapshot reconciliation; stale/partial/legacy rosters are unknown. This provides the order producer needed by native city-goal/governor orchestration without changing current gameplay or pretending those complete drivers are activated. The subsequent [normal native build coordinator](retail-ai-normal-city-build-pass.md) now consumes this current saved order and coordinates actual per-city requests/outcomes/shared demand; complete dynamic governor and activated whole-controller behavior remain open.

Versioned memory retains the last bounded owner page. A changed ordered checkpoint reexecutes that EXACT next page from the previous cursor; request/pin/frontier/membership/order and intermediate historical bounds cannot be sorted away, invented or contracted. Same-cursor order/proof/drain changes reject. An already-drained empty page does not create artificial proof progress (runtime RED -> GREEN). The typed root batch validates the original saved component and reexecutes changed drafts, excluding opaque-hash reordering or discarding of ordered history (runtime RED -> GREEN). These are Go-port boundary corrections, not new defects blamed on the original source.

## Acceptance

Source literals prove create Z -> acquire A gives [Z,A] despite a sorted [A,Z] snapshot; loss Z preserves [A], and recapture Z gives [A,Z]. Partial-parent checkpoint/codec restart preserves chronology, while a partial roster is never exposed as complete. Legacy omission/nonempty baseline/unsupported semantics/raw sort/missing page/policy rebinding/fabricated drain cases reject or stay unknown as appropriate.

Actual compiled-rules ordinary founding creates Z then A using two real standalone settlers, canonical reload after EACH accepted command, rejected mechanics and stale work-CAS checks. The resulting public snapshot sorts A before Z, but the admitted owner events produce [Z,A]. A real ordinary pass persists it; no standalone bookkeeping noop or RNG draw is used by this acceptance flow. Existing city/settlement privacy, intermediate bounds, events, work batching and other AI regressions remain green. Independent original-binary trace comparison remains deferred.

## Remaining scope

This is a running authorized chronology producer and durable order component, not a completed city-loop governor/whole AI. Nonempty pre-activation order remains unknown until a genuine empty baseline; no historical order is reconstructed from current IDs. Full new-game activation/retention policy, army/native-object order producers, economic/rank/buildability frames, source city-loop/first-war behavior and complete goal/controller integration remain under unchecked broad requirements.
