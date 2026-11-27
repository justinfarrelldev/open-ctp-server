package engine

import (
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Closed positive final actions: nuclear fuel-consuming armies, no bombard
// capability, no refuel destination, no cities/rush-buy candidates, no obsolete
// members, Gaia false (checked by matching inputs), and actual empty orders.
// This is not a blanket omission of opportunity/disband/army execution work.
func nativeSourceIdleNuclearFinalInputs(state State, actor string, runtime *rules.RuntimeRules) error {
	if len(state.Cities) != 0 || len(state.Overlays) != 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if !nativeSourcePlayerScriptsExclude(runtime, "BeginTurnExecute") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil || cursor == nil {
		return ErrNativeSourceFrameUnavailable
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return err
	}
	if raw, present := strategy.Scalar("DisbandArmyCount"); present {
		count, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || count < 0 || count > math.MaxInt16 {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	} // Absent means corrected zero, never the original uninitialized limit.
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil {
		return ErrNativeSourceFrameUnavailable
	}
	for _, unit := range state.Units {
		if unit.OwnerID != actor {
			continue
		}
		definition, known := runtime.Unit(unit.TypeID)
		if !known || definition.OriginalClass == nil || !definition.OriginalClass.Nuclear || definition.OriginalClass.CanBombard || definition.TransportCapacity != 0 || definition.NativeBegin == nil || !definition.NativeBegin.NoFuelThenCrash || unit.Fuel < 0 || unit.Fuel >= math.MaxInt32 || unit.TransportID != "" || unit.InSpace {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		for _, obsolete := range definition.ObsoleteBy {
			if containsString(n.Advances, obsolete) {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
		}
	}
	for _, army := range state.Armies {
		if army.OwnerID == actor && !nativeArmyOrdersKnownEmpty(army) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	// BombardAdjacentEnemies returns at CanBombard=false. GetMinFuel is not
	// INT_MAX, so each no-order army enters RefuelAirplane and CONTINUES before
	// EntrenchOrder. No cities/carriers/airfields proves GetNearestRefuel=false.
	// IsObsolete=false proves the entire disband body returns before map reads.
	return nil
}

func (s *nativeSourceResolutionSession) finishSourceMatchingActions(ref NativeSourceCallbackReference, bombardChecked bool) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	player, known := playerByIDValue(*s.state, s.actor)
	if !known || player.NativeIndex == nil || s.state.NativeSourceTurn.StopPlayer == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	armies, err := SourceActorArmyRoster(*s.state, s.actor)
	if err != nil {
		return err
	}
	stop := *s.state.NativeSourceTurn.StopPlayer == int32(*player.NativeIndex)
	if player.Controller != ControllerAI {
		if !stop {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		return nil
	}
	if len(armies) == 0 {
		if err := s.queueNativeSourceAICityRush(ref); err != nil {
			return err
		}
		if err := s.startNativeAIGaiaCountdown(ref); err != nil {
			return err
		}
		if !stop {
			return s.requestSourceDirectorEnd(ref)
		}
		return nil
	}
	if s.refuelMove.ref == ref {
		if err := s.queueNativeSourceRefuelMove(ref); err != nil {
			return err
		}
	} else if s.strategicComplete {
		other := s.sources.nativeParticipantProgress.strategicOpportunity.remainingArmies(*s.state, armies)
		if len(other) > 0 {
			if err := s.queueNativeSourceEntrench(ref, other, false); err != nil {
				return err
			}
		}
	} else if err := nativeSourceIdleNuclearFinalInputs(*s.state, s.actor, s.runtime); err != nil {
		if s.bombardOrder.ref == ref {
			if err := s.queueNativeSourceBombardOrder(ref); err != nil {
				return err
			}
		}
		// An aircraft with a finite fuel budget continues before EntrenchOrder.
		u, sortie := unitByID(*s.state, s.bombardOrder.offer.UnitID)
		if s.bombardOrder.ref != ref || !sortie || !nativeSourceAirSortieReady(*u, s.runtime) {
			if err = s.queueNativeSourceEntrench(ref, armies, bombardChecked); err != nil {
				return err
			}
		}
	}
	if err := s.queueNativeSourceAICityRush(ref); err != nil {
		return err
	}
	if err := s.startNativeAIGaiaCountdown(ref); err != nil {
		return err
	}
	director := s.state.NativeSourceTurn.Director
	if director == nil || director.GameActions == nil || director.GameActions.Count != 0 || director.GameActions.EndTurnRequested || len(armies) > MaxNativeSourceEvents {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackMatchResources, s.actor); err != nil {
		return err
	}
	// CtpAi_ProcessMatches increments once per actual source army, then queues
	// each BeginTurnExecute at TAIL. The pending scalar follows those real GEVs.
	director.GameActions.Count = int32(len(armies))
	events := make([]NativeSourceEvent, 0, len(armies))
	for _, id := range armies {
		events = append(events, NativeSourceEvent{Kind: NativeSourceEventBeginTurnExecute, Actor: s.actor, SubjectID: id})
	}
	if err := s.insertBatch(nativeSourceTail, events); err != nil {
		return err
	}
	if !stop {
		return s.requestSourceDirectorEnd(ref)
	}
	return nil
}

func nativeSourceEmptyArmyExecutionInputs(state State, event NativeSourceEvent, runtime *rules.RuntimeRules) error {
	if !nativeSourcePlayerScriptsExclude(runtime, "BeginTurnExecute") || state.NativeSourceTurn == nil || state.NativeSourceTurn.Director == nil || state.NativeSourceTurn.Director.GameActions == nil || state.NativeSourceTurn.Director.GameActions.Count <= 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if army, known := armyByID(&state, event.SubjectID); known && (army.OwnerID != event.Actor || !nativeArmyOrdersKnownEmpty(*army)) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) runEmptyArmyExecution(f *physicalEventFork) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	event := *s.state.NativeSourceTurn.Events.Current
	if err := nativeSourceEmptyArmyExecutionInputs(*s.state, event, s.runtime); err != nil {
		return err
	}
	if _, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackBeginTurnExecute); err != nil {
		return err
	}
	var trial *nativeSourceResolutionSession
	if next, ok := f.copyFields(*s.state); ok {
		t := *s
		t.state = &next
		trial = &t
	} else {
		f = nil
		var err error
		trial, err = s.cloneTrial()
		if err != nil {
			return err
		}
	}
	// ArmyBeginTurnExecute decrements BEFORE its army validity test. Empty
	// orders also make CheckAddEventOrder and ExecuteOrders no-ops; Executed
	// must NOT become true. Missing/dead army still retires this pending action.
	trial.state.NativeSourceTurn.Director.GameActions.Count--
	if trial.state.NativeSourceTurn.Director.GameActions.Count < 0 {
		return fmt.Errorf("source Director action counter underflow")
	}
	if trial.state.NativeSourceTurn.Director.GameActions.Count == 0 && trial.state.NativeSourceTurn.Director.GameActions.EndTurnRequested {
		// Headless authoritative local producer: retry the retained actual end
		// cause only after the last real army event decrements, before lookup.
		trial.state.NativeSourceTurn.Director.GameActions.EndTurnRequested = false
	}
	writer := privateEventWriterTurn
	if f != nil {
		writer = f.writerTurn
	}
	if err := trial.finishSourceEventCandidate(trial.state.Phase.Turn, writer, nil); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	if f != nil {
		f.turn = s.state.NativeSourceTurn
	}
	return nil
}
