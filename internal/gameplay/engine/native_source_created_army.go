package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"slices"
)

func nativePendingCreatedArmy(state State, actor, armyID string) bool {
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil {
		return false
	}
	for _, city := range state.Cities {
		if city.OwnerID != actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
			continue
		}
		b := city.NativeEconomy.TurnState.UnitBuild
		if b == nil || b.ArmyID != armyID || b.UnitID == "" || b.CreatedArmySerial == 0 {
			continue
		}
		if e := h.Events.Current; e != nil {
			if e.Kind == NativeSourceEventCreatedArmy && e.Actor == actor && e.SubjectID == armyID && e.Serial == b.CreatedArmySerial {
				return true
			}
			if e.Kind == NativeSourceEventCreateUnit && e.Actor == actor && e.Serial == b.CreateSerial {
				return true
			}
		}
		for _, e := range h.Events.Queue {
			if e.Kind == NativeSourceEventCreatedArmy && e.Actor == actor && e.SubjectID == armyID && e.Serial == b.CreatedArmySerial {
				return true
			}
		}
	}
	return false
}
func nativeSourceCreatedArmyInputs(state State, e NativeSourceEvent) error {
	if e.Kind != NativeSourceEventCreatedArmy || !nativePendingCreatedArmy(state, e.Actor, e.SubjectID) {
		return ErrNativeSourceFrameUnavailable
	}
	army, known := armyByID(&state, e.SubjectID)
	if !known || army.OwnerID != e.Actor || !nativeArmyOrdersKnownEmpty(*army) || len(army.UnitIDs) != 1 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}
func (s *nativeSourceResolutionSession) runNativeSourceCreatedArmy() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	if err = nativeSourceCreatedArmyInputs(*trial.state, e); err != nil {
		return err
	}
	if err = enterNativeSourceCallback(trial.state, NativeSourceCallbackCreatedArmyAI); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackCreatedArmyAI)
	if err != nil {
		return err
	}
	army, _ := armyByID(trial.state, e.SubjectID)
	u, known := unitByID(*trial.state, army.UnitIDs[0])
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	d, known := trial.runtime.Unit(u.TypeID)
	if !known || d.NativeSettlement == nil || d.NativeSettlement.Land || d.NativeSettlement.Water || d.NativeSettlement.Mountain || d.NativeSettlement.Space {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	program, err := trial.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	for _, goal := range program.Records("Goal") {
		if (slices.Contains(goal.Record.Values("TargetType"), "AttackUnit") || slices.Contains(goal.Record.Values("TargetType"), "SpecialUnit")) && slices.Contains(goal.Record.Values("TargetOwner"), "Self") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	player, _ := playerByIDValue(*trial.state, s.actor)
	cursor, err := nativeParticipantCursorFor(*trial.state, s.actor, trial.runtime)
	if err != nil {
		return err
	}
	work := trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if work == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	work.NewSquads = append(work.NewSquads, retail.AllocationSquad{ID: army.ID, Agents: []retail.AllocationAgent{{ID: army.ID, Executable: true}}})
	copyRef := ref
	// AI-072: do not distribute hidden army identities through the original
	// blind foreign AttackUnit/SpecialUnit broadcast loop.
	work.SquadBirths = append(work.SquadBirths, NativeSourceSquadBirth{Version: nativeSourceLiveSquadBirthVersion, ArmyID: army.ID, NativeIdentityHash: cursor.NativeIdentityHash, Turn: trial.state.Phase.Turn, Revision: trial.state.Revision, Sequence: trial.state.EventSequence, Changed: true, Callback: &copyRef})
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
