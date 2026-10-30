# Durable actual command rejection evidence

## Purpose and source boundary

Native scheduler/task failure handling (`ai/strategy/goals/ctpgoal.cpp:Execute_Task`, `ai/strategy/scheduler/scheduler.cpp:Match_Resources`) requires an actual body result, not proposal admission or an inferred missing insertion. The ordinary server already produces immutable owner `order.rejected` notifications for a queued body that was valid at planning but no longer executable at resolution. The 128-notification presentation window is not a complete actor event history. Its eviction is a Go integration/retention gap, NOT an original CTP2 bug.

The new optional `ctp2-ai-own-command-rejections-v1` family retains exactly those actual ordinary failed-body notifications in their accepted parent event. Each fact preserves the command token and complete immutable notification, with an explicit recipient for filter-before-number SQL. It contains no command payload, failed trial state, hidden terrain, error reason, resource grant or execution permission. Immediate rejected commands commit no event or history. Planning-only acceptance and successful insertions cannot create a rejection fact. Legacy/human owners emit none.

## Canonical lifetime and privacy

The existing private nonserialized trace owns the new slice across internal resolution/trial clones. Initial ordinary Apply still discards any supplied transient trace. Notification construction is unchanged; journaling records the same immutable result, without additional IDs, resources, RNG or commands. Taking the batch clears the trace and retains optional-family omission for older events. Rejection-only batches retain the existing explicit empty city family rather than migrating older schemas.

Private facts stay inside canonical event storage, never the public projection or public event transport. Owner readers use a distinct rejection cursor/entry/page/source, separate from city and production ordinals. The closed SQL family variant shares the same actor-before-number/LIMIT query and 32-parent,128-entry+lookahead,8MiB read bounds. Foreign fact counts/ordinals/bytes do not enter own pages. Missing older families are absent, not failed commands.

## Strict read and refactor

`AIGateway.RejectionObservationHistory` requires the current active server AI actor and explicit private-history profile. It verifies fixed frontier, parent continuity, pins, schema, recipients, exact entry prefixes, ordinal continuity and nested notification authority. Unknown shapes, null/missing fields, global ordinals, foreign inner recipients, future turns, unrelated notification contents, malformed rejection identity or noncanonical descriptive command tokens fail closed. Command tokens are descriptive, NOT a supported-action registry or authority; a consumer must still bind the exact typed submitted request.

The shared private `actorHistoryFamily` transport extracts the existing production-history paging/admission mechanics without exposing SQL-family selection to callers or merging public cursor types. Production's insertion-specific and rejection's notification-specific validators remain separate. All existing production-history admission, fixed-frontier, legacy, actor, cancellation, gap, actual PostgreSQL and operation tests pass unchanged after the refactor. Read operations never persist cursors, debit demand or resolve controller work themselves.

## Actual acceptance

An ordinary simultaneous replacement removes an original queue head;129 subsequent originally valid retention proposals become invalid when their real bodies run. Only the replacement journals one insertion. Every rejected body journals its original command/type/notification in source resolution order; the first rejection survives in the parent event even though the actual presentation window has evicted it.

The acceptance writes this REAL accepted parent event to disposable PostgreSQL JSONB and reads through the closed actor SQL query and strict admission. All129 facts, including the evicted first result, remain available. The reader's one-fact lookahead and second partial-parent read preserve the last fact without replay/drop. Inserting a foreign rejection canary leaves own bytes/count/order/ordinals unchanged. Separate gateway tests exercise exact bounded pagination, active owner/profile/frontier requirements, pins/gaps, cancellation and malformed nested authority. Engine tests cover event JSON restart, trial slice ownership, human/legacy omission and no planning/discarded-insertion credit.

RED logs: `/tmp/ctp-retail-ai-rejection-history-red.log` (missing engine family API), `/tmp/ctp-retail-ai-rejection-read-red.log` (missing typed source/admission API). GREEN/review/actual SQL logs use the same prefix plus `rejection-history-green`, `rejection-read-green`, `rejection-refactor`, `rejection-review`, `rejection-postgres`. These API REDs are not represented as runtime defects in the original game.

## Remaining work

This increment implements the real rejection JOURNAL and authorized bounded SOURCE. The subsequent [explicit durable governor consumer](retail-ai-governor-rejection-history.md) now retains its own bounded cursor/frontier and resolves actual evicted queued-build results through exact source proof, next-city choice and ordinary CAS/restart. Existing notification-only invocations remain unchanged and cannot migrate; their evicted results stay unknown. Do not hydrate a fake current projection, infer failure from absent insertion, or silently rebind old outcome policy. Retained clear/cancel/removal results, cross-turn/global phase reconciliation, abort/retry and full controller activation remain open. Independent original-binary verification remains deferred.
