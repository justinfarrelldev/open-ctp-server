package engine

import (
	"context"
	"reflect"
	"slices"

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
	if err := s.callbackDispatchAdmission().ordinal(s.state, NativeSourceCallbackBeginScheduler); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	return nil
}

// Bind PRE/POST to the original held event before normalizing the trial.
func (s *nativeSourceResolutionSession) beginSchedulerReference(read callbackInputRead) (NativeSourceCallbackReference, error) {
	var ref NativeSourceCallbackReference
	if err := s.checkRoots(); err != nil {
		return ref, err
	}
	current := s.state.NativeSourceTurn.Events.Current
	if current != nil && (current.Callback == NativeSourceCallbackConsiderNuclearWar || current.Callback == NativeSourceCallbackDirectorReleaseScheduler) {
		// PRE and POST used to check cancellation before raw admission. Re-read
		// the frontier after the borrowed checkpoint; never switch handlers here.
		expected := current.Callback
		if err := s.check(); err != nil {
			return ref, err
		}
		current = s.state.NativeSourceTurn.Events.Current
		if current == nil || current.Callback != expected {
			return ref, ErrNativeSourceFrameUnavailable
		}
	}
	if current == nil || !s.processing {
		return ref, ErrNativeSourceFrameUnavailable
	}
	var err error
	// PRE and POST bind the actual held event before its former cloneTrial;
	// do not let codec normalization repair the original admission inputs.
	switch current.Callback {
	case NativeSourceCallbackConsiderNuclearWar:
		if !nativeSourcePlayerScriptsExclude(s.runtime, "BeginScheduler") {
			return ref, ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := nativeSourceBeginSchedulerEntry(*s.state, *current, s.runtime); err != nil {
			return ref, err
		}
		ref, err = read.reference(s, current.Callback)
	case NativeSourceCallbackDirectorReleaseScheduler:
		ref, err = s.directorReleaseReference()
	}
	return ref, err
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

// The detached task or scheduler PRIMARY wrote only its selected slot.
// FIFO writers can nevertheless replace foreign slot values. Compare them
// against the original private codec image, not against the selected row.
// Normalize every other turn field, including NeededTransport, as usual.
func (trial *nativeSourceResolutionSession) renewSelectedSchedulerSlot(before *NativeSourceSchedulerState, selected int) error {
	if trial.ctx != context.Background() {
		return trial.renewOwnedSourceTurn()
	}
	next, err := copySelectedSchedulerSlot(trial.state.NativeSourceTurn, before, selected)
	if err == nil {
		trial.state.NativeSourceTurn = next
	}
	return err
}

func copySelectedSchedulerSlot(turn *NativeSourceTurnState, before *NativeSourceSchedulerState, selected int) (*NativeSourceTurnState, error) {
	if before == nil || turn.Scheduler == nil || len(before.Slots) != len(turn.Scheduler.Slots) || selected < 0 || selected >= len(before.Slots) {
		return copyOwnedSourceTurnFields(turn)
	}
	for i := range before.Slots {
		if i != selected && !samePhysicalValue(reflect.ValueOf(&before.Slots[i]), reflect.ValueOf(&turn.Scheduler.Slots[i])) {
			return copyOwnedSourceTurnFields(turn)
		}
	}
	header, scheduler := *turn, *turn.Scheduler
	scheduler.Slots = scheduler.Slots[selected : selected+1 : selected+1]
	header.Scheduler = &scheduler
	next, err := copyOwnedSourceTurnFields(&header)
	if err != nil {
		return copyOwnedSourceTurnFields(turn)
	}
	slots := make([]NativeSourceSchedulerSlot, len(before.Slots))
	copy(slots, before.Slots)
	slots[selected] = next.Scheduler.Slots[0]
	next.Scheduler.Slots = slots
	return next, nil
}

func (trial *nativeSourceResolutionSession) runBeginSchedulerInTrial(ref NativeSourceCallbackReference) error {
	cur := trial.state.NativeSourceTurn.Events.Current
	if cur == nil {
		return ErrNativeSourceFrameUnavailable
	}
	switch cur.Callback {
	case NativeSourceCallbackConsiderNuclearWar:
		if err := trial.compareDispatchReference(ref, NativeSourceCallbackConsiderNuclearWar, trial.actor); err != nil {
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
			if err := trial.renewSchedulerProducerDiplomacy(); err != nil {
				return err
			}
		}
		if err := trial.renewAfterSchedulerPre(); err != nil {
			return err
		}
		fallthrough
	case NativeSourceCallbackBeginScheduler:
		var before *NativeSourceSchedulerState
		selected := -1
		if trial.ctx == context.Background() && trial.state.NativeSourceTurn.Scheduler != nil {
			if player, ok := playerByIDValue(*trial.state, trial.actor); ok && player.NativeIndex != nil {
				selected = *player.NativeIndex
				image := *trial.state.NativeSourceTurn.Scheduler
				image.Slots = slices.Clone(image.Slots)
				before = &image
			}
		}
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
		if err := trial.renewSelectedSchedulerSlot(before, selected); err != nil {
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
