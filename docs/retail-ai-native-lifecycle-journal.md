# Actual own native physical lifecycle journal

This is an explicitly versioned, fresh-only **observation** component, not full
scheduler/all45 execution, source-phase activation, lifetime permission or complete
native-game acceptance. Existing baseline-v1 and old physical-body pins are not
migrated. The live heuristic remains unchanged.

## Construction and authoritative source callbacks

- `State.NativeLifecycleJournal`, version
  `ctp2-source-own-lifecycle-journal-v1`, retains only per-owner immutable INITIAL
  source cohort/birth plus the actual continuing mutation highwater. It does not
  replace `NativePhysicalOrder` or sole canonical `Army.UnitIDs`.
- `InitializeNativeLifecycleJournal(&state, actor)` belongs at the ACTUAL actor
  birth frontier, AFTER genuine initial appends/grouping and BEFORE initial
  normalization/events. It captures those initial units ONCE; initial appends do
  not also become continuing production births. Repeated/old initialization
  rejects. Late participants use their real nonzero birth frontier, never an
  invented zero baseline. The separate baseline-v1 state is not rewritten.
- `NativePhysicalUnitAppended/Mutated/Removing` record actual creation, reference/
  type/space/cargo changes, ownership loss/acquisition and removal. Real ordinary
  create/join/leave callbacks record grouping from actual canonical arrays. Actual
  removal does not also fabricate a later living-unit ungroup event. Upgrade now
  calls the same physical mutation path; a genuine runtime RED found that missing
  Go callback (not an original CTP2 defect).
- Transfers produce SEPARATE own loss/own acquisition facts. The old owner never
  receives the new owner's identity, cargo or private origin. Removal is positive
  callback evidence, not current snapshot absence. Same-ID transfer-away/back and
  removal/recreation remain distinct recorded facts even when final IDs agree.
- `AIObservationBatch.LifecycleSchema/Lifecycle` uses the actual accepted command
  trace, including internal round/trial deep clones. Queue acceptance, stale CAS,
  rejected mechanics and discarded preflight do not mint events/counters. No extra
  gameplay IDs, RNG, resources, privilege or source policy decisions are added.

Source reviewed read-only: `Player.cpp::InsertUnitReference`1134 and
`RemoveUnitReference`1376; `UnitData.cpp::ResetUnitOwner`2075–2121,
`ChangeArmy`5316; `ArmyData.cpp::Insert`446 and `GroupUnit`812;
`cellunitlist.cpp::Insert/DelIndex`25/697; actual
`robot/aibackdoor/dynarr.h::DelIndex`476. Append/stable-delete/reentry order is
preserved, not guessed from IDs or global birth ordinals. Source grouping
capacity corruption remains excluded by the separately audited ordinary guards.

## Exact current DTO/history APIs

- `OwnNativeLifecycleCursor` and Inspector equivalent return only that owner's
  copied initial cohort and current mutation highwater. Projection field
  `native_lifecycle` is omitted for unknown/legacy history. This is not a unit or
  city lifetime token; no such token is invented here.
- `Projection.NativePhysicalOrder` carries the existing owner-filtered current
  actor/cell/cargo roster plus `Armies []AIPhysicalArmyFact`. Army members come
  from the SOLE canonical fresh-marker `Army.UnitIDs` in actual order. Outer army
  keys are transport-sorted only, **not Player.m_all_armies encounter history**.
  Own-filtered cells never certify foreign absence. Selected-nil preappend state
  remains unknown/omitted; malformed actual metadata fails closed.
- New optional physical-body `physical_order_version` explicitly binds any
  `own_armies_before/after` metadata to `ctp2-source-physical-rosters-v1`. Old
  unselected body events emit none and cannot admit new ordered-army claims.
  This is reference provenance, NOT proof that every native body effect exists.
- `ai.NativeLifecycleHistorySource.NativeLifecycleObservationHistory` and
  `AIGateway` implementation return a distinct typed fixed-frontier cursor/page.
  `Store.NativeLifecycleWindow` reuses the same32-parent/128-fact+lookahead/8MiB
  actor-filter-BEFORE-number SQL. Global ordinals, raw combat/covert/caller fields
  and foreign facts cannot cross the boundary. Closed required/null/duplicate/
  unknown primitive/nested admission checks actual participant identity hash,
  baseline frontier and current actual highwater. Missing/pruned source history
  is explicitly incomplete, never success/consumption.

Parent must authenticate these NEW source claims and reservations in the SAME
locked original command/work CAS. The prior strict419 families, a checksum,
current DTO equality or this highwater alone are not historical source authority.
No shared AI root/driver ownership is changed by this component.

## Executed TDD/review/validation

Missing-API REDs (not runtime defects):
`/tmp/ctp-native-lifecycle-journal-api-red.log`,
`/tmp/ctp-native-lifecycle-history-api-red.log`,
`/tmp/ctp-native-lifecycle-view-api-red.log`,
`/tmp/ctp-native-current-physical-dto-red.log`.

Genuine runtime RED→GREEN:
- `/tmp/ctp-native-lifecycle-upgrade-runtime-red.log`: ordinary actual type change
  lacked the canonical physical/journal callback.
- `/tmp/ctp-native-body-army-profile-red.log`: old unselected body profile admitted
  newly supplied ordered-army historical references.
- `/tmp/ctp-native-lifecycle-source-birth-red.log`: actual TEMP-PG source reader
  admitted same-owner but substituted participant-birth hash. It now binds the
  actual current immutable birth and callback frontier.

Literal actual callback tests cover initial[Z,A], production, group, transfer,
loss/removal, same-ID away/back/recreation, strict closed state, deep ownership,
rejected/stale work and simultaneous/hybrid queued-vs-resolved distinction.
Actual ordinary create[Z,A]→leave→move→disband restarts after EVERY command, then
real TEMP-only PostgreSQL32794 JSONB/gateway partial-parent continuation preserves
all five mutations. Foreign inserted canaries leave own page bytes/count/order
identical; substituted own source-birth hash rejects. The ordinary group/body
journal also retains actual source member order across restart, while old legacy
armies keep their previous lexical behavior/omission.

Full selected-installation repository tests, actual TEMP-PG six-package tests,
six-package race and vet have passed during this increment. Exact temporary
lane-local freeze393 was regenerated for the full repository gate and BOTH files
restored byte-for-byte before commit. Final staged-tree gates/hook are recorded
with the delivery hash; no permanent freeze inventory is shipped here.

Remaining: actual new source execution-frame binding (legacy simultaneous turn
clock is NOT certified native before-year chronology), complete durable lifecycle
replay/per-task source claims/retirement, all40/45 source bodies and goal dispatch,
transport/rally/opportunity/phase integration, parent roots and complete native
multi-goal/full-game/restart/huge-turn acceptance. These tests do not close those
requirements. Only independent binary/vendor verification is deferred.

Final isolated INDEX-snapshot validation (not a new git worktree) passed selected
`go test ./...`, actual TEMP-PG six-package `-race` and `go vet ./...` using exact
local freeze390. The snapshot excludes preserved unfinished pending-task/native
body-registry WIP. Its initial asset-guard failure was only absent git metadata;
rerunning with the existing read-only git/index scope passed, no guard was weakened.
Logs: `/tmp/ctp-native-lifecycle-staged-{all,race,vet}.log`. Actual worktree's
BOTH shared freeze files still match their original SHA256s. The unchanged normal
`swag init` pre-commit hook is used for the atomic delivery.

Source replay review then exposed a genuine Go journal defect: createArmy was
recording each member against the same final whole-group array. New runtime RED
`/tmp/ctp-native-lifecycle-group-prefix-red.log` requires actual ArmyData::Insert
prefixes[Z] then[Z,A]. Shared create now appends each real member before recording
its callback; final ordinary state/cost/order is unchanged for all controllers.
This is not an original defect and does not invent a snapshot-derived prefix.

## Continuing source replay value (next OWN increment)

`ai.ObservedNativeLifecycle` is an EMBEDDED observation value, not a new root or
an independent canonical roster. Exact APIs:
`InitializeObservedNativeLifecycle`, `ReplayObservedNativeLifecycle`,
`DrainObservedNativeLifecycle`, `ReconcileObservedNativeLifecycle`,
`EncodeObservedNativeLifecycle`, `DecodeObservedNativeLifecycle`.

Initialization consumes ONLY the actual owner initial baseline, even when called
later; it does not hydrate past units/groups from a current snapshot. Replay uses
strict owner/birth/counter/parent-ordinal/revision continuity and actual ordered
callback prefixes. Member `ArrivalMutation` points to an actual own arrival
callback (zero ONLY for genuine initial members), NOT a canonical permission or
unit lifetime token. Removal/recreation of the SAME string ID appends a NEW
observed arrival reference; transfer-away/back cannot collapse into final owner
snapshot equality. Actual stable deletion/reentry order and current explicit
army membership are retained. Outer army order here describes observed EXPLICIT
groups only, not a claimed complete native implicit-agent creation chronology.

Partial-parent source pages survive raw canonical codec restart. Immutable parent
revision is retained across pages, not overwritten by a new snapshot. Fixed old
frontiers drain before starting the newer observation frontier. A bounded drain
reads at most32 actual pages (128 facts each), indexes once and compacts removals
once per PAGE, never repeatedly reindexes the world per callback/choice. Unknown
history/current physical DTO remains UNKNOWN. Only a fully drained source stream
can reconcile exact CURRENT actual actor order, own unit references and sole
canonical semantic group arrays. That reconciliation NEVER proves an earlier
body outcome/consumption. Codecs are structural values, not historical authority;
parent must independently reexecute actual source replay for proposed root work.
No private root store, policy phase, pass/noop, command or resource grant is added.

Actual TEMP-only PostgreSQL ordinary create→leave→move→remove gateway test now
passes real source pages through this replay, canonical codec restart after the
partial first parent, source continuation and exact current physical reconciliation.
Literal source tests reject gaps, reused IDs/birth rebinding, reordered/duplicate/
substituted facts, absent callbacks falsely labelled complete, final-snapshot
substitution for the first group prefix, and immutable-parent revision changes.
Missing-current-physics stays unknown after a complete source drain. Additional
closed admission now bounds EVERY own reference BEFORE encoding and rejects
case-folded alias keys instead of Go JSON overwriting a canonical primitive.

Executed missing-API RED:
`/tmp/ctp-native-lifecycle-replay-api-red.log`,
`/tmp/ctp-native-lifecycle-drain-api-red.log`.
Genuine runtime RED→GREEN:
`/tmp/ctp-native-lifecycle-replay-parent-revision-red.log`,
`/tmp/ctp-native-lifecycle-reference-bound-red.log`,
`/tmp/ctp-native-lifecycle-case-alias-red.log`.
Source-snapshot frame equality and command/work CAS, per-task body claims,
terminal retirement, parent root/source policy factory, genericV2 dispatch and
native all45/full games/huge-turn scope STILL remain open. No component test is
being represented as that acceptance.

## Parent integrated review (0c2eb3b +67d9f40 +f4188f3)

Parent retains every independent diplomacy/physical/ordinary/city/rejection trace family, deep-copying both diplomacy and new lifecycle rather than choosing one during conflicts. Existing native participant/genesis/identity DTOs remain alongside new current physical/lifecycle DTOs. SourceTurn/preflight-denial, actual request context, current environment/root-envelope admission, fuel and genuine generic removal hooks remain intact. New history uses the existing SAME-snapshot actorHistoryFamily.authorize seam, not the older requireProfile API.

A genuine parent codec RED found retained references were not checked: over-source-bound IDs, impossible space/cargo/tile placement and positive arrival callbacks with their actual reference stripped were accepted. The structural validator now bounds references with the SAME4096-byte physical source limit, forbids NUL/invalid identifiers/placement and requires a positive arrival's actual reference. Genuine initial cohort references can still be absent/unknown; they are never fabricated from current state. The initial proposed1025-byte test threshold was corrected to actual4097 beyond the existing source4096 bound, rather than tightening supported source IDs. These structural checks are NOT historical authentication. Regression: native_lifecycle_review_test.go, `/tmp/ctp-native-lifecycle-parent-reference-{red,green}.log`.

Full selected-installation plus actual TEMP PostgreSQL, all six affected full race suites and vet pass (`/tmp/ctp-native-lifecycle-parent-{all,race,vet}.log`), exact462-file freeze and unchanged normal hook. Source replay/journal/current DTO integration is bounded evidence only. Full source scheduler callback/immutable per-task issuance/body spans/retirement, SAME original-CAS root/history/reservation reexecution, all native45 mechanics/source death interleaving/HP, actual complete four-mode native games and huge-turn budgets remain OPEN. Actual source unit death must eventually distinguish root-owner/world removal before recursive cargo deaths from final pool/army cleanup afterward; existing physical postorder alone is not that complete source callback graph.
