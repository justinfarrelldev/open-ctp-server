# Accepted native governor build demand ledger

## Source rule and AI-047 exclusion

`Governor::FillEmptyBuildQueues` shares assessed demand between city choices and decrements ONLY the inserted unit's desired role after successful BuildUnit. AI-047 excludes carrying its mutable list_num output from a previous city into final defense fallback.

`GovernorBuildLedger` now binds an explicit source assessment baseline to the game/actor/rule/catalog identity. Requests retain their OWN typed `OriginalGovernorBuildDecision`, actual eligible item/cost, city, original command ID and proposal revision/turn. Tracking a proposal consumes no demand, creates no unit and changes no ordinary queue. Only matching accepted owner insertion history creates a receipt. Different command IDs may be consumed as unrelated own history but never receive this phase's demand credit. Same-command wrong city/item/kind/cost/position, early revision, duplicate command/entry or foreign facts error.

`Demand()` derives current values from the immutable assessment plus accepted receipts; there is no separately mutable desired-count copy. Unit receipts subtract one from their OWN validated source role, including explicit Defense fallback. Nonunit receipts do not debit a role. Native signed in-range results remain signed, and checked subtraction rejects underflow. Source current inventory, support totals and garrison assessment stay at the original assessment boundary rather than being silently recomputed per request. Subsequent [positive deferred-rejection handling](retail-ai-build-rejection-outcomes.md) resolves failed requests without debit and preserves exact request indices across mixed outcomes.

## Replay and durable work

`ReadGovernorBuildHistory` calls the typed authorized production-history source for at most one caller-bounded page; a new snapshot cannot widen an already-draining frontier. Missing sources, changed bounds/frontiers and source gaps error rather than inventing an empty successful history. Production cursors are separate from city-family cursors. An explicit begin baseline consumes only already-assessed history through the current snapshot; no older/unrecorded queues are reconstructed. Replay preserves fixed-frontier draining, actor-relative ordinal/parent revision/turn order and exact partial-parent continuation. A known missing partial remainder is an explicit production-history gap (runtime RED -> GREEN), not a falsely complete page. The request phase cannot plan its next city before the prior receipt and current fixed frontier are consumed.

Typed `governor_build` work preserves versioned requests, receipts, last page and generation through canonical base64 bytes. Changed drafts must replay the SAME track/history transition; original demand/birth/baseline and already-issued requests cannot rebind. Raw private-work hashes cannot forge a new assessment or generation. Original saved turns are checked before any draft advances them. Terminal clear requires no pending request/drain, and its tombstone retains the generation. A new invocation uses a fresh explicit baseline/generation.

Multiple pure receipt/request updates collapse through `ControllerWorkBatch` to ONE original CAS on the next REAL ordinary action/pass. A rejected command advances neither queue nor work; a stale CAS cannot insert or credit twice. This is private policy memory, not a budget/queue/world authority or a cryptographic signature authenticating caller-fabricated history. The controller must obtain pages from the bounded authorized gateway and submit the exact tracked command identity; ordinary authority remains responsible for all mechanics.

## Actual source-backed acceptance

A real compiled fixture with two owned cities proves:

1. Defense U0 deficit25 beats Air U1 deficit20; the queued proposal leaves Defense desired5 unchanged.
2. Actual ordinary insertion/restart produces a matching command/EntryID/cost fact. Receipt consumption makes Defense desired4, not Air or a stale prior role.
3. Defense20 now ties Air20; native first-role tie picks Air/U1 for the second city.
4. The first receipt plus second request batch into one accepted second-command CAS. A second actual insertion/restart debits Air2->1 while Defense remains4.
5. A real ordinary pass persists both receipts. Clear/new invocation retains generation monotonicity and resets only the explicit baseline, never the old receipt identities.

A separate admitted empty selected sequence exercises guarded typed Defense fallback. Accepted receipt produces Defense0->-1 while Air2 stays unchanged, excluding the original stale role and preserving signed native arithmetic. Missing/foreign/substituted/duplicate/rewound facts, changed partial frontier, pending clear, opaque baseline/generation changes and postdated original work fail closed. Returned data is owned; no RNG is drawn by ledger logic. A standalone derived-demand getter duplicate-receipt RED was also fixed; durable admission already rejected that shape. This was a Go getter bug, not a newly attributed original defect. The history producer/gateway's prior actual PostgreSQL/JSONB/actor privacy evidence remains its separate prerequisite; these ledger tests use actual ordinary engine events, not independent retail traces.

## Unfinished full-governor work

This completes accepted-demand consumption for explicitly tracked normal append requests, NOT the full FillEmptyBuildQueues/whole-controller driver. Native city-list ordering and eligibility/economic/rank producers, first-turn-of-war replacement, complete archived deferred-command/cancel/abort handling (positive observed rejection support is separately implemented), active strategy/cache cadence and new-game policy activation remain open. A pending request with no accepted insertion stays pending and never receives success/debit from absence alone. Positive current owner rejection results now supply actual failed-body authority; missing/evicted evidence still does not. Complete retained outcome-history/retry/abort orchestration must supply actual authority rather than guess. Full forecast/population/roads/public works/trade/endgame behavior remains under unchecked broad items. Independent original-binary verification remains deferred.
