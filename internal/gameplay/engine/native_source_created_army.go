package engine

import (
	"context"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativePendingCreatedArmy(state State, actor, armyID string) bool {
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil {
		return false
	}
	if e := h.Events.Current; e != nil && e.Actor == actor && e.SubjectID == armyID && nativeSourceMatchedRuinCreatedArmy(state, *e) != nil {
		return true
	}
	for _, e := range h.Events.Queue {
		if e.Actor == actor && e.SubjectID == armyID && nativeSourceMatchedRuinCreatedArmy(state, e) != nil {
			return true
		}
	}
	if state.AIObservationTrace != nil && len(state.AIObservationTrace.annualBarbarianBirths) != 0 {
		if current := h.Events.Current; current != nil && current.Actor == actor && current.SubjectID == armyID && nativeAnnualBarbarianCreatedArmy(state, *current) {
			return true
		}
		for _, e := range h.Events.Queue {
			if e.Actor == actor && e.SubjectID == armyID && nativeAnnualBarbarianCreatedArmy(state, e) {
				return true
			}
		}
	}
	return nativePendingCityCreatedArmy(state, actor, armyID, 0)
}

func nativePendingCityCreatedArmy(state State, actor, armyID string, serial uint64) bool {
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil {
		return false
	}
	for _, city := range state.Cities {
		if city.OwnerID != actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
			continue
		}
		b := city.NativeEconomy.TurnState.UnitBuild
		if b == nil || b.ArmyID != armyID || b.UnitID == "" || b.CreatedArmySerial == 0 || (serial != 0 && serial != b.CreatedArmySerial) {
			continue
		}
		if e := h.Events.Current; e != nil {
			if e.Kind == NativeSourceEventCreatedArmy && e.Actor == actor && e.SubjectID == armyID && e.Serial == b.CreatedArmySerial {
				return true
			}
			if serial == 0 && e.Kind == NativeSourceEventCreateUnit && e.Actor == actor && e.Serial == b.CreateSerial {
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
	if e.Kind != NativeSourceEventCreatedArmy || e.Serial == 0 || (!nativeAnnualBarbarianCreatedArmy(state, e) && !nativePendingCityCreatedArmy(state, e.Actor, e.SubjectID, e.Serial) && nativeSourceMatchedRuinCreatedArmy(state, e) == nil) {
		return ErrNativeSourceFrameUnavailable
	}
	army, known := armyByID(&state, e.SubjectID)
	if !known || army.OwnerID != e.Actor || !nativeArmyOrdersKnownEmpty(*army) || len(army.UnitIDs) != 1 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

// CreatedArmy does not need an escort for a non-settler, a human, or a
// peacefully registered owned settler. A real wartime escort decision stays
// separate; missing war facts are not evidence of peace.
func nativeCreatedArmyEscortAdmission(ctx context.Context, state State, actor string, ability *rules.RuntimeNativeUnitSettlement, runtime *rules.RuntimeRules) error {
	if ctx == nil || ability == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !ability.Land && !ability.Water && !ability.Mountain && !ability.Space {
		return nil
	}
	player, known := playerByIDValue(state, actor)
	if !known {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.Controller == ControllerHuman {
		return nil
	}
	if runtime == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	warCount, err := nativeSourceOwnAtWarCount(ctx, state, actor, runtime)
	if err != nil {
		return err
	}
	if warCount != 0 {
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
	if !known {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// A funded settler is already safe in its own city; its next move and
	// escort assignment belong to the ordinary scheduler, not production.
	if !nativePendingCityCreatedArmy(*trial.state, e.Actor, e.SubjectID, e.Serial) {
		if err := nativeCreatedArmyEscortAdmission(trial.ctx, *trial.state, s.actor, d.NativeSettlement, trial.runtime); err != nil {
			return err
		}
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
	player, known := playerByIDValue(*trial.state, s.actor)
	cursor, err := nativeParticipantCursorFor(*trial.state, s.actor, trial.runtime)
	scheduler := trial.state.NativeSourceTurn.Scheduler
	if err != nil || cursor == nil || !known || scheduler == nil || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(scheduler.Slots) {
		return ErrNativeSourceFrameUnavailable
	}
	work := scheduler.Slots[*player.NativeIndex].Work
	if work == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if nativeAnnualBarbarianCreatedArmy(*trial.state, e) {
		delete(trial.state.AIObservationTrace.annualBarbarianBirths, e.Serial)
	}
	var ruinMove *NativeSourceCallbackReference
	if b := nativeSourceMatchedRuinCreatedArmy(*trial.state, e); b != nil {
		ruinMove = copyMapValue(&b.move)
		trial.state.AIObservationTrace.matchedRuinArmy = nil
	}
	work.NewSquads = append(work.NewSquads, retail.AllocationSquad{ID: army.ID, Agents: []retail.AllocationAgent{{ID: army.ID, Executable: true}}})
	copyRef := ref
	// AI-072: do not distribute hidden army identities through the original
	// blind foreign AttackUnit/SpecialUnit broadcast loop.
	work.SquadBirths = append(work.SquadBirths, NativeSourceSquadBirth{Version: nativeSourceLiveSquadBirthVersion, ArmyID: army.ID, NativeIdentityHash: cursor.NativeIdentityHash, Turn: trial.state.Phase.Turn, Revision: trial.state.Revision, Sequence: trial.state.EventSequence, Changed: true, Callback: &copyRef, RuinMove: ruinMove})
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
