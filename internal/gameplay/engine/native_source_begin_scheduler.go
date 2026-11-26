package engine

import (
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// BeginScheduler is produced by the actual held Director item, never an
// arbitrary cached clock or ordinary policy envelope. Positive AI target and
// hostile-command branches remain unsupported.
func nativeSourceBeginSchedulerEntry(state State, event NativeSourceEvent, runtime *rules.RuntimeRules) error {
	player, known := playerByIDValue(state, event.Actor)
	if !known || (player.Controller != ControllerHuman && player.Controller != ControllerAI) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.Controller == ControllerAI {
		if err := nativeSourceClosedAINuclearInputs(state, event.Actor, runtime); err != nil {
			return err
		}
	}
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Director == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.NativeIndex == nil || state.NativeSourceTurn.Scheduler == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(state.NativeSourceTurn.Scheduler.Slots) || state.NativeSourceTurn.Scheduler.NeededTransport == nil || state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	d := state.NativeSourceTurn.Director
	if d.Held == nil || d.Held.Actor != event.Actor || d.Held.SchedulerEventSerial != event.Serial {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

// CtpAi_ConsiderNuclearWar (ctpai.cpp686–727) returns BEFORE computing a target,
// war age or RNG for a non-robot. This is a real source guard, not a fabricated
// empty nuclear policy. A robot instead needs the closed no-target branch:
// zero cached arsenal, or sole-participant positive weapons with known empty
// army order queues. Positive targeting/launch remains unavailable. PRIMARY and Director POST remain
// mandatory afterward; positive nuclear target/command work remains closed.
func (s *nativeSourceResolutionSession) considerNuclearInTrial(ref NativeSourceCallbackReference) error {
	player, _ := playerByIDValue(*s.state, s.actor)
	if player.Controller == ControllerAI {
		row := nativeDiplomaticParticipantFor(s.state, s.actor)
		// ComputeNuclearLaunchTarget resets the real scalar. The admitted
		// branch has no target: Target either exits on count0 or executes
		// ClearOrders with every actual nuclear army's head proved empty.
		// No unknown orders are silently discarded and no target is assigned.
		row.Nuclear.Target = -1
		row.Nuclear.LastConsideration = &ref
	}
	if err := enterNativeSourceCallback(s.state, NativeSourceCallbackBeginScheduler); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	return nil
}

// One private world spans the PRE -> PRIMARY -> POST callbacks of the same
// held Director event. Never consume ProcessMatches here: its actual queue
// position and any policy factory belong to the enclosing dispatcher.
func (s *nativeSourceResolutionSession) runBeginSchedulerCallbacks() error {
	if err := s.checkRoots(); err != nil {
		return err
	}
	current := s.state.NativeSourceTurn.Events.Current
	if current != nil && (current.Callback == NativeSourceCallbackConsiderNuclearWar || current.Callback == NativeSourceCallbackDirectorReleaseScheduler) {
		// PRE and POST used to check cancellation before raw admission. Re-read
		// the frontier after the borrowed checkpoint; never switch handlers here.
		expected := current.Callback
		if err := s.check(); err != nil {
			return err
		}
		current = s.state.NativeSourceTurn.Events.Current
		if current == nil || current.Callback != expected {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if current == nil || !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	var ref NativeSourceCallbackReference
	var err error
	// PRE and POST bind the actual held event before its former cloneTrial;
	// do not let codec normalization repair the original admission inputs.
	switch current.Callback {
	case NativeSourceCallbackConsiderNuclearWar:
		if !nativeSourcePlayerScriptsExclude(s.runtime, "BeginScheduler") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := nativeSourceBeginSchedulerEntry(*s.state, *current, s.runtime); err != nil {
			return err
		}
		ref, err = CurrentNativeSourceCallbackReference(*s.state, s.actor, current.Callback)
	case NativeSourceCallbackDirectorReleaseScheduler:
		ref, err = s.directorReleaseReference()
	}
	if err != nil {
		return err
	}
	return s.runOwnedCallbacks(runtimeRulesForState, func(trial *nativeSourceResolutionSession) error { return trial.runBeginSchedulerInTrial(ref) })
}

// Only after ownedCallbackTrial and the non-escaping nuclear PRE. PRE wrote
// diplomacy and callback/header fields, never the scheduler. Transfer that
// privately owned, already normalized branch; don't scan it to detach it again.
// Turn has a closed shape, optional scheduler, and no whole-turn size limit.
func (trial *nativeSourceResolutionSession) renewAfterSchedulerPre() error {
	prior := trial.state.NativeSourceTurn
	header := *prior
	header.Scheduler = nil
	next, err := copyOwnedSourceTurnFields(&header)
	if err != nil {
		return err
	}
	next.Scheduler = prior.Scheduler
	trial.state.NativeSourceTurn = next
	return nil
}

func (trial *nativeSourceResolutionSession) runBeginSchedulerInTrial(ref NativeSourceCallbackReference) error {
	cur := trial.state.NativeSourceTurn.Events.Current
	if cur == nil {
		return ErrNativeSourceFrameUnavailable
	}
	switch cur.Callback {
	case NativeSourceCallbackConsiderNuclearWar:
		if err := ValidateNativeSourceCallbackReference(*trial.state, ref, NativeSourceCallbackConsiderNuclearWar, trial.actor); err != nil {
			return err
		}
		if err := trial.considerNuclearInTrial(ref); err != nil {
			return err
		}
		if !trial.canContinueCallbackRun() {
			break
		}
		// PRE can write the AI's nuclear scalar and source reference. Preserve
		// the diplomacy envelope codec, including its rejection/size bounds.
		player, _ := playerByIDValue(*trial.state, trial.actor)
		if player.Controller == ControllerAI {
			v, err := ownedStateCopier.CopyReflect(reflect.ValueOf(trial.state.NativeDiplomacy))
			if err != nil {
				return err
			}
			trial.state.NativeDiplomacy = v.Interface().(*NativeDiplomacyState)
		}
		if err := trial.renewAfterSchedulerPre(); err != nil {
			return err
		}
		fallthrough
	case NativeSourceCallbackBeginScheduler:
		if err := trial.runUnrankedSchedulerPrimaryInTrial(); err != nil {
			return err
		}
		if !trial.canContinueCallbackRun() {
			break
		}
		var err error
		ref, err = trial.directorReleaseReference()
		if err != nil {
			return err
		}
		// Goal removal, squad changes, sort provenance, and insertion write the
		// turn branch. POST must see precisely its normalized representation.
		if err := trial.renewOwnedSourceTurn(); err != nil {
			return err
		}
		fallthrough
	case NativeSourceCallbackDirectorReleaseScheduler:
		if err := trial.releaseDirectorInTrial(ref); err != nil {
			return err
		}
	default:
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
