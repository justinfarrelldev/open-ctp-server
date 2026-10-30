# Native governor deferred build rejection outcomes

## Source and ordinary authority

`Governor::FillEmptyBuildQueues` (governor.cpp:2380+) decrements a role only when BuildUnit returns insert_ok. Failed insertions must not consume shared desired counts or crash the controller. AI-047's typed fallback correction still applies only to accepted unit insertions.

The server's simultaneous/hybrid authority may accept an intent but later reject its body because earlier ordered commands changed eligibility. `engine.applyPolicyCommand` uses an untouched resolution baseline to distinguish a previously valid order from corrupt data. A suppressed body emits an immutable owner-only `order.rejected` notification from `recordRejectedOrderNotification`; no insertion evidence is emitted for that body. This is actual existing ordinary authority, not a new AI privilege or guessed command outcome.

`RejectGovernorBuildRequest` now consumes that positive result for the pending exact command, only after production history is drained through the SAME current snapshot. Missing insertion, missing/evicted notification, partial history, or an older drained frontier cannot become failure or success. Malformed/foreign/other-command/wrong-kind/stale/future/conflicting observations fail or remain unknown. A contradiction between an actual insertion receipt and rejection of the same tracked command fails closed (runtime RED -> GREEN; a Go outcome adapter bug, not an original source defect).

## Persistent exact outcomes

New ledger invocations explicitly opt into `ctp2-observed-build-rejection-v1`. The optional version/failure fields omit for old accepted-only work; loading/replaying old accepted receipts does not activate rejection behavior. Active invocation semantics cannot rebind. Clear/new invocation is the explicit version boundary.

Accepted receipts and failed-body observations together cover an exact ordered request prefix, with at most one pending request. Rejected indices permit the later accepted receipt to refer to its actual request rather than its receipt-array position. Duplicate, overlapping, out-of-order or skipped resolutions fail. Only accepted unit receipts debit their own typed role; failure observations do not debit anything. Later insertion evidence cannot resurrect an already rejected command. The next source request cannot predate the prior accepted/rejected outcome.

Failures retain immutable owner command-result data and its observation revision/consumed frontier after notification eviction. Domain checkpoint reexecution requires the actual current projected notification when NEW failure progress is claimed; raw private-work checksums cannot manufacture it. Pure history-page/failure/next-request updates collapse to one CAS on the next actual ordinary command. Rejected mechanics and stale work commit no duplicate changes. No bookkeeping noop is used and no RNG is drawn by outcome logic.

## Actual acceptance and fixture distinctions

An actual simultaneous ordinary sequence fills the 256-entry queue with 256 accepted insertions and rejects the 257th tracked body. Its source proposal was prepared while genuinely eligible, then submitted after competing ordinary planning receipts; the work CAS remained current and ordinary mechanics revalidated it. This intentionally tests a delayed proposal's real deferred rejection, NOT a new fresh queued-view eligibility producer. The existing public queued view suppresses additional production options; this test does not weaken that contract or fabricate current eligibility.

Every command is canonically reloaded. The rejected request has a real own notification and no insertion receipt. Its 256 unrelated actual insertion facts are consumed in TWO bounded 128-entry pages with exact partial-parent continuation, then the failure is observed without changing Defense desired5. A second city's fresh native choice therefore stays Defense, not the Air tie that successful insertion would have produced. Those pure pages/failure/request updates share one actual second-command CAS. That subsequent queue really resolves, and its request index1 receipt decrements Defense5->4 once while Air2 stays unchanged. An actual round-complete checkpoint/restart preserves both outcomes, including after the notification is no longer in the projected window.

The initial fixture tried to plan after other own queued actions (where public eligibility is deliberately unavailable), then tried an unbounded 256-fact replay page. Those were fixture/scope errors, not production defects; the final fixture uses a genuinely eligible delayed proposal and the real bounded pagination contract. Earlier checklist prose incorrectly said a 33/32 capacity test; the authoritative MaxProductionQueueEntries and test actually use 257/256. That evidence wording is corrected, not silently treated as a different limit.

## Remaining full-governor work

These are positive observed deferred-rejection outcomes, not complete native city-loop/first-war replacement/abort orchestration or whole-controller activation. An unobserved result evicted from the notification window stays unknown and needs authorized retained outcome history; absence is never proof. Source city ordering, economic/rank/buildability producers, complete queued multi-action observation/driver semantics, event retention/baselines and the remaining governor/controller phases remain under the unchecked broad requirements. Independent retail-binary verification remains deferred.
