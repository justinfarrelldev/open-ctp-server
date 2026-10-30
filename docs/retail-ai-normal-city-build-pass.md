# Coordinated normal native city build pass

## Source and boundary

`Governor::FillEmptyBuildQueues` (governor.cpp:2380+) visits the owner's native city list forward, skips nonempty queues in its NORMAL branch, chooses from the active strategy and shares desired-unit demand only after an inserted body. First-turn-of-war clearing is a distinct source branch; it is NOT silently implemented by normal appends.

`BeginNormalGovernorBuildPass` now requires the saved, CURRENT, fully reconciled native city-order component, not a caller-sorted city list or stale snapshot fallback. It captures an owned static closure copied from `OriginalGovernorBuildPolicy`: catalog identity, all roles/lists, ordered sequences/elements/rules and thresholds. Static closure admission retains native signed32 counts and rejects invalid/duplicate IDs, dangling sequence rules, malformed nested lists and nonfinite values. Active policy and source cohort cannot rebind during the pass.

This static sidecar is controller policy memory, not a new world/rules authority or cryptographic authentication of a caller-fabricated catalog. Production constructors obtain it from the existing pinned active compiler. Dynamic economic/rank/eligibility observations remain explicit, revision/turn/game/actor/pin/city-bound inputs; the complete missing native dynamic producers are NOT claimed from fixture facts.

## One source step, actual outcome before next city

`NextNormalGovernorBuild` advances one native city or body proposal. Known nonempty own queues are skipped without replacement; lost/foreign cohort references never issue commands. Missing/stale city facts or unavailable ordinary eligibility stay unknown, not successful visits. A known guarded no-choice or known unadvertised selected item is a non-inserting visit and consumes no desired role. These safe unavailable branches do not reproduce native invalid-index/assert-only fallback failures (AI-012).

The selector restores the pinned static closure, replaces caller demand with the ledger's accepted-derived assessment, replaces caller static settings/lists and uses the source robot branch for this server-AI API. Preparing a request appends the exact current native visit; direct uncoordinated tracking cannot bypass the pass. Only an actual accepted insertion receipt debits its typed role (AI-047); positive observed deferred rejection resolves that body's slot WITHOUT debit. A pending body, partial production-history drain or stale event frontier blocks the next city.

Optional pass metadata omits from old ledgers. Version/policy/cohort and prior visits are immutable. Every changed ordered step is reexecuted at the current snapshot by the typed work domain; opaque hashes cannot fabricate a busy skip, reorder the cohort, replace policy or clear unvisited cities. Only the latest bound dynamic city frame is retained, rather than duplicating the entire unit catalog for every historical visit. Existing request/accepted/failure histories remain exact. Pure history/city steps collapse through the original one-CAS work batch on a REAL ordinary command/pass, never bookkeeping noops.

## Actual source-backed acceptance

The actual native-city fixture first founds Z then A with compiled rules and real events/canonical reload. Its source order is [Z,A], while its public snapshot sorts [A,Z]. The normal coordinator consumes the saved exact native order, selects Z/Defense from deficit25>Air20, and cannot select A before actual accepted insertion. It then consumes the real insertion/restart receipt: Defense drops5->4 and ties Air20, so native first-role tie chooses A/Air. Receipt plus next-city progress use ONE original CAS on the second real queue command. Another actual insertion/restart finishes that city, and a real ordinary pass persists the completed coordinated outcomes. Rejected mechanics and stale CAS advance neither action nor work twice; no RNG is drawn.

Other cases cover busy/lost/full-safe-no-choice/unadvertised/missing eligibility branches; stale/foreign facts; positive rejection retaining the next native city's Defense choice; incomplete clear; stale roster birth; malformed static closure and raw forged skip/cohort/policy. Initial missing-API RED -> GREEN established the coordinator. Runtime REDs tightened saved native count widths/nested-list admission (Go decoder bugs, not original CTP2 defects). A synthetic rejection test originally advanced its snapshot revision without refreshing ordinary eligibility: that was a fixture error, not permission to bypass the actual revision binding.

## Remaining implementation

This coordinates the NORMAL native build phase using admitted explicit frames; it does NOT complete the full governor or activate the live retail controller. Source current economy/rank/full-cell/player-city eligibility producers, explicit first-turn-of-war replacement, retained missing rejection history/abort, cross-phase/global cache/strategy cadence and new-game activation remain open. Frozen invocation cohorts are retained through separate ordinary command boundaries; newly acquired cities are not silently spliced into this invocation. Full event/phase reconciliation must govern the next invocation. Independent original-binary verification remains deferred.
