# Explicit source first-war city build pass

## Predicate: every current own war matters

`Diplomat::FirstTurnOfWar` (diplomat.cpp:6087) skips civilization0, self and absent player slots. ANY relevant own declare-war agreement duration greater than1 returns false, even if another war is fresh. Otherwise at least one duration1 is required. It is not an unconditional first turn of any newly added war.

`retail.AssessFirstTurnOfWar` preserves that predicate from explicitly authorized OWN treaty clocks. Nil duration is unavailable; explicit -1 is no agreement. Missing/incomplete roster or existence/clock knowledge cannot establish true or no-war. A known older war independently establishes false despite other unknowns. Counts/durations remain checked/wide; duplicate/malformed slots or clocks and cancellation fail. This does not obtain dates from an undisclosed global war census or guess them from current boolean regard.

`ObserveGovernorFirstWar` binds an owned clock-frame copy and the derived result to actor/game/pins/revision/turn. A first-war city invocation requires known TRUE, and saved boundary identity/time/clock truth cannot rebind. Normal and legacy pass metadata omit the destructive-mode boundary. This increment initially used explicit supplied source clocks. The subsequent [ordinary own-war timing producer](retail-ai-observed-war-history.md) now derives current own dates and the boundary from actual explicitly pinned ordinary war/pass state, without supplied clock fixtures. Complete intermediate treaty-event/attack/ended-war histories remain open.

## Versioned first-war phase

`BeginFirstWarGovernorBuildPass` requires the same CURRENT saved native city order and compiled static closure as the normal phase, but persists the separate `ctp2-source-first-war-city-build-pass-v1` mode. The normal entry cannot silently execute a first-war pass, and a first-war entry cannot act on a normal pass.

A busy own city now computes its native replacement from the supplied bound clear-candidate dynamic frame, then requires an explicit exact owner replacement quote. It emits only the ordinary atomic edit. An empty city uses the normal append body. Missing quote/eligibility stays unknown with no visit or destructive action. Known invalid/no-choice/unadvertised replacement records a non-inserting visit WITHOUT clearing the old queue (AI-012). Native free shield preservation is not replayed: ordinary human/AI head-change loss stays authoritative (AI-048).

The saved pass walks the frozen source city cohort forward. Pending insertion/rejection and undrained history block further cities; actual accepted edit/append operations alone derive the typed demand debit. This retains AI-047's own-role correction, exact immutable body requests, generation/pin/header validation, current-step reexecution and one original CAS for multiple local source updates. The invocation's original boundary remains explicit across command/restart boundaries; full turn-aged/cross-phase reconciliation belongs to the unfinished global driver, not an implicit new timing inference.

## Actual body acceptance

The actual compiled fixture has native order [Z,A], with an existing U1 queue and9 stored production at Z, and an empty A queue. A source-justified known first-war clock frame is explicitly supplied (not represented as a production timing observation). The phase selects Z/Defense as one ordinary edit; invalid mechanics preserve its old queue/production/work, accepted mechanics replace it with actual U0 and shared stored0, and stale CAS cannot repeat it. Every action is canonically reloaded.

The actual edit receipt decrements Defense5->4 and preserves the mode/boundary. At empty A, the shared deficit tie now picks Air; the phase emits ordinary append rather than an unnecessary replacement. Receipt/next-city progress share one real CAS. After actual insertion/restart, the phase completes and a real ordinary pass persists both typed outcomes. No bookkeeping noop, RNG draw or private resource write occurs.

Review tests cover missing/stale replacement quote, safe full/no-choice and unadvertised items without clearing, unknown/older/foreign/stale/false boundary rejection, valid-but-different clock-roster rebinding, normal metadata omission and distinct entry modes. Native first-war cases include fresh plus old war, incomplete roster, excluded slots, wide old clock, explicit no agreement and cancellation.

## Remaining full-AI requirements

The source predicate and explicit-frame first-war coordinator are implemented, not the complete governor/controller. Complete retained intermediate treaty-declaration/termination/attack histories, fresh clear-candidate economy/rank/full-cell/buildability observations, retained missing command outcomes/abort, cross-invocation cadence and new-game/live retail activation remain open. No source-backed body fixture substitutes for those missing producers. Independent original-binary verification remains deferred.
