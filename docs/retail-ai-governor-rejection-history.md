# Explicit durable governor failed-body consumption

## Policy and source

`FillEmptyBuildQueues` debits a desired role only after successful insertion; failed commands must resolve without debit before visiting the next source city. The server's accepted planning receipt is not that body result. The [actual rejection journal/source](retail-ai-command-rejection-history.md) now feeds an explicit new-invocation `ctp2-source-build-rejection-history-v1` policy, not a fabricated current notification or inferred missing insertion.

`EnableGovernorBuildRejectionHistory` is permitted only on a pristine newly born governor invocation before requests/visits. Saved notification-only and accepted-only invocations cannot acquire this policy; legacy JSON still omits the entire history and optional failure-entry fields. Identity, generation, birth, source assessment, original baseline and the optional history schema/baseline are immutable. The same explicit birth composes with the source native-city coordinator; existing normal/first-war defaults are not silently changed.

## Independent bounded family state

The ledger owns a distinct rejection cursor, fixed drain frontier, observed revision/turn, and latest bounded page. It never casts another family's cursor into a reader. Only internal coordinate comparison shares implementation. `ReadGovernorBuildRejections` requests at most one bounded authorized page; returned frontier/count cannot differ from the request. A newer snapshot cannot widen an in-progress drain.

Production insertion history must FIRST be drained through the SAME current snapshot. This prevents accepting a rejected result while a matching accepted insertion remains unread. The rejection replay validates pins/schema/actor, exact cursor and partial-parent ordinal/revision/turn continuity, finite bounds, current snapshot limits, and the known parent remainder. Missing remainder wraps `ErrRejectionHistoryGap`; missing result, even in a complete empty page, does not resolve a pending request. An already-drained empty page is a true no-op, not artificial bookkeeping proof.

Every fact remains positive ordinary owner authority. An exact tracked request additionally requires the correct append/edit command type, immutable command ID, appropriate turn and later actual parent revision. Its accepted/rejected outcomes form the same exact ordered request prefix. A failure retains the sparse actual history entry and immutable notice. It never debits a role. Duplicate/substituted results, accepted/rejected contradictions and later resurrection fail closed. Untracked genuine failures advance the actor cursor without changing this governor's demand. A prior genuine notification observation may be enriched with its exact journal entry; a changed notification or duplicate entry cannot replace it.

Next request/next city and invocation clear wait for current complete enabled rejection history as well as the production boundary. Partial failure proof is not a license to discard the remaining known history. The source typed root preparer reexecutes each changed bounded rejection-page transition. Raw new checksums cannot invent failure without a page, rewrite demand/baseline/policy, or replace sparse history evidence. Multiple pure production/rejection/outcome/next-city transitions collapse onto the NEXT real ordinary command's original CAS. No noop loop or independent mutable result store was added.

## Actual execution and restart acceptance

The acceptance extends the existing real simultaneous queue test, retaining its old notification-only variant unchanged:

1. Freeze an actually eligible native Defense proposal with desired5. Submit256 competing valid ordinary queue plans, then the tracked proposal with its actual work CAS.
2. Submit129 more genuinely baseline-valid own queue proposals. Real resolution inserts256 bodies, rejects the tracked body, then rejects129 later bodies. The tracked rejection is ACTUALLY evicted from the128-notification window.
3. Canonical reload retains the pending request and explicit policy. Drain the256 actual insertions in two128-fact pages; untracked successes do not debit this assessment.
4. Consume130 actual rejected-body facts in two bounded pages, retaining the tracked sparse proof and finishing exact actor ordinal continuity. No current projected notification is hydrated or required. Defense stays5.
5. Native next-city choice remains Defense. Replay outcome/history/new request through one original real ordinary work CAS. Actual acceptance of request1 debits Defense to4 exactly once; request0 remains failed with its durable entry.
6. Canonical restart after every real command, stale CAS rejection, a further real round-complete checkpoint, and later notification absence preserve the mixed actual outcome indices and demand. No source fixture clocks or fabricated results stand in for the failed body.

Separate review tests cover explicit native-city birth/request composition, fixed-frontier widening rejection, partial-parent missing remainder, duplicate proof, source bound violations, raw checksum/policy/baseline/demand/source-entry laundering, legacy omission, and no artificial empty-page mutation. The initial synthetic helper accidentally retained its saved ledger while trying to create a new invocation; its work was explicitly reset to build a genuinely new fixture. This was a fixture error, not a relaxed migration rule. The empty-page mutation RED exposed a Go-port bookkeeping bug, fixed without attributing it to original CTP2.

Evidence logs: `/tmp/ctp-retail-ai-governor-rejection-history-red.log`, `...-history-green.log`, `...-actual.log`, `...-history-review.log`, and `...-empty-red.log`. Missing-API RED and observed runtime assertion RED are distinguished.

## Remaining full-AI scope

The newly explicit consumer closes retention of ACTUAL queued build rejections beyond presentation eviction. An absent result or an old event that never journaled a rejection remains unknown; existing invocations are not migrated or reconstructed. Complete clear/cancel/removal outcomes, retry/abort, cross-family/turn-aged global phase reconciliation, fresh native dynamic governor facts and complete controller activation remain open. This is not a complete governor or activated retail controller claim. Independent original-binary verification remains deferred.
