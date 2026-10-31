# Actual ordinary physical queue bindings and body callback spans

Explicit `RuntimeRules.NativePhysicalQueueVersion = "ctp2-source-physical-queue-binding-v1"`
requires physical-rosters-v1. Old unselected bytes/mechanics are unchanged. The
server mints `TurnPolicyCommand.NativePhysicalBinding` ONLY after real ordinary
preflight. Both controllers use the same actor/pins/actual participant birth,
execution-versioned normalized request and frozen unit/ordered army/cargo refs.
This is not a per-unit birth-token store, AI brain or independent execution cursor.

Actual removal/type/owner/transport/space/group callbacks invalidate touching
pending entries ONCE, before same-ID reuse. Movement/HP/MP alone do not. The
resolver must record normal `order.rejected` once, never silently delete a body.
Since turns.Apply has already emptied the persisted queue before resolution,
`StartNativePhysicalQueueBatch(*State, []turns.Command) error` derives a deep-owned
execution-only guard map in the EXISTING aiObservationTrace from actual entries.
`RetireNativePhysicalQueueEntry(*State, turns.Command) (bool,error)` removes the
CURRENT entry BEFORE its trial; true requires ordinary rejection and skipping its
mechanics. Accepted trials retain other invalidations; failed trials discard them.
Opaque `turns.Command.NativePhysicalBinding` bytes survive policy conversion;
canonical pending bindings alone survive restart. Parent's new physical frame
loop must call these same helpers, not independently reconstruct current guards.

Optional `AIPhysicalBodyObservation.Lifecycle *AIPhysicalBodyLifecycleSpan` records
actual same-actor native identity and before/after callback highwaters at real
body entry/finish. HP/MP-only bodies have equal endpoints. Both physical-body and
source-physical profiles are required; selected owner journal source admission
binds actual birth/current highwater. These spans and observed ArrivalMutation
refs require complete authenticated lifecycle source replay. They are NOT
permission tokens, goal completion, or automatically covered by old strict419.

## TDD and review evidence

Read actual Player::Insert/RemoveUnitReference, UnitData::ResetUnitOwner,
ChangeArmy, ArmyData::Insert/ExecuteOrder plus ordinary Go upgrade/group/death.
Actual initially legal A→B then A→C, where B also upgrades to C, reproduced C under
human/AI × simultaneous/hybrid (`/tmp/ctp-physical-queue-runtime-red.log`). GREEN
preserves B and one exact second rejection after canonical restart with unchanged
RNG. API compile RED is separate (`/tmp/ctp-physical-queue-api-red.log`). Tests
cover all six lifetime mutations/reuse, first frontier preservation, normal move
noninvalidation, original stale work CAS, selected missing journal, deep-owned
active trials and actual two-callback failed grouping rollback. Fixture transport
frontier and required space reentry corrections were not mechanics defects.

Additional real runtime REDs fixed null/duplicate/case-aliased guard admission and
selected pending binding removal. Typed semantic requests, nested groups/cargo,
required/null/unknown/version/reference/byte bounds and legacy omission are closed.
Actual TEMP PostgreSQL32794 ordinary create→leave→move→remove with every-command
canonical restart yields spans0→2→3→4→5. Source substituted-birth admission runtime
RED (`/tmp/ctp-physical-body-span-source-red.log`) is fixed by actual journal
birth/highwater admission, not a checksum. Actor-before-number SQL/foreign canary
and existing real gateway remain authoritative. TEMP tables only, one connection.

Full selected repository, affected race/actual-PG and vet gates are recorded with
the atomic commit. Temporary exact freeze files are restored byte-for-byte; normal
hook unchanged. Existing fullgames are regressions ONLY. All40/45 native effects,
genericV2 authenticated per-task retirement, parent root/source factory and actual
native games/huge-turn acceptance remain OPEN; no activation is claimed.

Exact staged INDEX snapshot (not a worktree) passed selected `go test ./...`,
seven affected actual-PG `-race` packages and `go vet ./...`; temporary freeze405.
Logs `/tmp/ctp-strategic-queue-index-{all,race,vet}.log`, all exit0. First snapshot
run lacked the existing readonly ctp2 asset symlink (harness failure); restored
readonly link and reran ALL gates without weakening tests. Actual shared freeze
originals match `/tmp/ctp-native-lifecycle-freeze-backup/original.sha256`.

## Parent integrated queue/body-span review

Parent preserves actual old-year source-frame resolution/context/preflight-denial plus EVERY independent observation family/deep clone and SINGLE native controller decoder. Real ordinary resolved batches call StartNativePhysicalQueueBatch and retire each CURRENT binding BEFORE its own trial; actual future source-event dispatch must reuse these same helpers. Actual source-body history uses the parent's SAME-snapshot actorHistoryFamily.authorize seam, binding spans to actual immutable owner birth/highwater—not a preliminary unlocked state read.

New parent runtime RED passed an actual server-admitted queued upgrade through the real policy transport/start-batch helpers, then stripped its binding at retirement. The helper previously accepted/deleted the active guard. It now rejects that mismatch BEFORE removal, preserving the original active guard so the genuine entry can still retire. Regression native_physical_queue_review_test.go, `/tmp/ctp-native-physical-queue-parent-retirement-{red,green}.log`. This is a Go guard defect, not an original CTP2 finding. Queued admission/absence is still not an actual body or goal result.

Full selected-installation/actual TEMP PostgreSQL, NINE full affected race suites and vet pass with exact471-file freeze/unchanged hook (`/tmp/ctp-native-queue-army-transit-parent-{all-final,race-final,vet-final}.log`). Full source scheduler invocation/body registry/all45 effects and per-task SAME-original-CAS historical reexecution/retirement/reservations, complete event graph and native games/huge-turn acceptance remain OPEN.
