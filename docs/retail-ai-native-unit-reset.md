# Shared source unit movement reset

Explicit optional `ctp2-source-unit-reset-v1` requires the existing exact movement/HP profiles. No importer, default, old game or controller activation selects it. Existing exact-MP v1 without this new selector keeps its prior bytes/semantics and missing reset flags stay unknown.

## Mechanics and one authority

`rules.SourceUnitResetMovement` implements `UnitData::ResetMovement` (`UnitData.cpp:592–642`): LossMoveToDmgNone first; otherwise LossMoveToDmgTwo uses max(2.0, raw MaxMovePoints * exact HP * independently stored MaxHPr); otherwise the raw product. Only positive wonder/feat boat additions follow, for Sea OR ShallowWater. Two means two source points, not two 100-point steps. Raw MaxHPr is not inferred from effective maximum HP. Invalid metadata, extensions, nonfinite arithmetic and source-range overflow reject instead of wrapping. Real selected Warrior has LossMoveToDmgNone and resets to100; the independent raw literal fixture covers fractional damage and reciprocal branches.

`Unit.NativeMovement.Current` remains the only live points resource. Optional owned `ResetFlags` in that namespace capture actual IS_ENTRENCHING and ALREADY_PERFORMED_SPACE_TRANSITION, with genuine false constructor values. Existing `Unit.Fortified` and `FirstMove` remain the sole entrenched/FIRST_MOVE fields. Canonical state requires complete flags only under the new selector. Closed codecs reject null/duplicate/unknown/version/alias mistakes, and canonical clones, physical facts and owner projections deep-copy the child. Foreign flags never enter the viewer DTO or influence its bytes.

Actual ordinary fortify now sets IS_ENTRENCHING under this profile, not immediate defense. Reset promotes only if the OLD FIRST_MOVE was true, then sets FIRST_MOVE and clears the transition flag. Ordinary army movement cancels pending entrenchment via the same actual move body. Old profiles keep immediate server fortification. The original IndicateSpaceTransition method has no active external call site in the supplied source search; no invented ordinary SpaceLaunch setter was added.

## Shared private kernel and bounded deaths

`resetNativeSourceUnits` is a PRIVATE ordinary-engine callback kernel, not event admission or a second scheduler. It captures actual actor unit array order, including cargo, and runs every reset before collecting deaths. Source CheckForRefuel may fill fuel but ResetMovement restores the freshly computed points; the cargo refuel test proves fuel300/current100, not current0 or a bonus refill. Foreign facilities retain the approved AI-039 exclusion.

Deaths then visit exactly the captured logical prefix forward through the shared source Kill/material/pollution kernel. Real earlier carrier death cannot dispatch a later cargo death twice. AI-093 documents/excludes DynamicArray::KillList's capacity-sized cleanup over a length-sized temporary; the three-death regression proves actual birth order, real support removal, signed pollution21 and restart equality. A genuinely later pollution overflow rolls back all earlier resets and death effects. Cancellation/probes/missing flags cannot publish a prefix. The callback uses the caller context, allocates no IDs/events/work and draws no RNG.

Source CheckForRefuel reads raw m_pos even in space. The current legacy orbital schema does not retain that source position. A real runtime RED caught erroneously treating it as known no-refuel: fuel-bearing orbital reset is now explicitly unavailable rather than guessing from a blank tile. Complete raw orbital position/source body support remains required.

## Tests and review

Persistent evidence: `/home/justi/Projects/ctp-ai-parity-recovery/unit-reset-*`.

- Arithmetic/kernel missing-API compile REDs precede implementation; the runtime-validation helper return-arity correction was a compile integration mistake, not a source mechanics defect.
- Real runtime REDs: owner DTO child alias, premature entrenchment, movement retaining pending entrenchment, unknown extension mask treated as nonboat, and missing orbital position falsely certified.
- Fixture correction: cargo capacity must be present at genuine carrier append, not changed afterward to manufacture a missing source cargo array.
- The added missing-death-pollution review case already passed through the existing shared death guard; it is recorded as `unit-reset-death-knownness-review-green.log`, not a fabricated runtime RED.
- Full selected repository with actual TEMP PostgreSQL, seven FULL affected race suites, vet and exact509-entry production freeze pass. Normal pre-commit hook is unchanged.

Source review also checked `Player.cpp:1808–1830`, source forward KillList in both supplied DynArr copies, `UnitData::Entrench/Detrench:3195–3233`, and source army movement's actual Detrench callback at `ArmyData.cpp:5973–5975`. No independent binary execution is claimed.

## Still required

The actual `GEV_ResetAllMovement` primary handler (`PlayerEvent.cpp:240–246`) must invoke this kernel at its GLOBAL TAIL position, as queued by the active `PlayerTurn.cpp:195–199`. Active Player.BeginTurn queues pollution/cities/production/support/improvements, invokes enemy-vision enqueueing, queues agreements then ResetAllMovement, and later queues revolt/endgame/unit/army/government/finish work; Strengths.Calculate is inline before those tails drain. The obsolete inline BeginTurn block in Player.cpp is not authority for that event ordering. A generic PlayerBegin reference alone does not prove a reset event ran; this patch does not call the kernel prematurely or mint a new source scope. Complete event/command-tail dispatch, source-year/frontier join, orbital position, remaining exact-MP planners/queues/bids, all40/45 families and actual four-mode native whole games/performance remain open. The completed private mechanics must not be mistaken for that still-open dispatcher/controller acceptance.
