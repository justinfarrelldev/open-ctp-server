package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceUnitCtorBound(state *State, u *Unit, s *nativeSourceResolutionSession) bool {
	if state == nil || s == nil || s.state != state || !s.processing || s.ctx == nil || s.runtime == nil || s.runtime.ContentHash != state.Rules.ContentHash || (s.purpose != nativeParticipantExecute && s.purpose != nativeParticipantReadPlan) || s.unitCtorID == "" || u == nil || u.ID != s.unitCtorID || u.OwnerID != s.actor || state.NativeSourcePreflight || s.sources.nativePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return false
	}
	e := state.NativeSourceTurn.Events.Current
	if e == nil || e.Kind != NativeSourceEventCreateUnit || e.Callback != NativeSourceCallbackCreateUnit || e.Actor != u.OwnerID {
		return false
	}
	city, known := cityByID(*state, e.SubjectID)
	return known && city.OwnerID == u.OwnerID && city.TileID == u.TileID && city.NativeEconomy != nil && city.NativeEconomy.TurnState != nil && city.NativeEconomy.TurnState.UnitBuild != nil && city.NativeEconomy.TurnState.UnitBuild.CreateSerial == e.Serial && city.NativeEconomy.TurnState.UnitBuild.UnitTypeID == u.TypeID && city.NativeEconomy.TurnState.UnitBuild.UnitID == ""
}
func nativeSourceCreateUnitInputs(state State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	city, known := cityByID(state, event.SubjectID)
	if event.Kind != NativeSourceEventCreateUnit || !known || city.OwnerID != event.Actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return ErrNativeSourceFrameUnavailable
	}
	b := city.NativeEconomy.TurnState.UnitBuild
	if b == nil || b.Completed || b.UnitID != "" || b.CreateSerial != event.Serial || b.Producer.Actor != event.Actor || b.Producer.PlayerRound != event.PlayerRound || b.Producer.FrameTurn != event.Turn {
		return ErrNativeSourceFrameUnavailable
	}
	d, known := r.Unit(b.UnitTypeID)
	if !known || d.SourceIndex != event.UnitSourceIndex {
		return ErrNativeSourceFrameUnavailable
	}
	return nativeSourceFundedUnitInputs(state, NativeSourceEvent{Kind: NativeSourceEventBuildFront, Actor: event.Actor, SubjectID: city.ID}, r)
}
func (s *nativeSourceResolutionSession) runNativeSourceCreateUnit() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackCreateUnit); err != nil {
		return err
	}
	if err = nativeSourceCreateUnitInputs(*trial.state, e, trial.runtime); err != nil {
		return err
	}
	city, _ := cityByID(*trial.state, e.SubjectID)
	b := city.NativeEconomy.TurnState.UnitBuild
	head := city.Queue[0]
	newID := producedUnitID(*trial.state, city.ID, head.ID)
	trial.unitCtorID = newID
	err = completeUnitProductionContext(trial.state, city, head, trial.runtime, trial, fmt.Sprintf("source-create-unit:%d:%s", e.Serial, b.EntryID))
	trial.unitCtorID = ""
	if err != nil {
		return err
	}
	u, known := unitByID(*trial.state, newID)
	// Locate only the actual newly produced member on its exact retained seed.
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	b.UnitID = u.ID
	definition, _ := trial.runtime.Unit(head.ID)
	if runtimeUnitDefinitionHasEffect(definition, EffectIsTrader) {
		// Player::CreateUnit returns immediately after adding this object to
		// its TraderUnit array and increasing transport points; no army exists.
		if u.OwnerID != s.actor || u.ArmyID != "" || physicalOnMap(*u) || u.NativeTraderPosition == nil || u.NativeTraderPosition.TileID != city.TileID || !nativeTraderPresent(*trial.state, u.ID) {
			return ErrNativeSourceFrameUnavailable
		}
	} else {
		army, known := armyByID(trial.state, u.ArmyID)
		if !known || army.OwnerID != s.actor || len(army.UnitIDs) != 1 || army.UnitIDs[0] != u.ID || army.NativeOrders != nil {
			return ErrNativeSourceFrameUnavailable
		}
		army.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
		b.ArmyID, b.CreatedArmySerial = army.ID, trial.state.NativeSourceTurn.Events.NextSerial
		if err = trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventCreatedArmy, Actor: s.actor, SubjectID: army.ID}); err != nil {
			return err
		}
	}
	if err = enterNativeSourceCallback(trial.state, NativeSourceCallbackCityCreateUnit); err != nil {
		return err
	}
	// FinishCreatingUnit's first actual AfterCurrent child precedes queue finish.
	b.ZeroSerials[0] = trial.state.NativeSourceTurn.Events.NextSerial
	if err = trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventZeroProduction, Actor: s.actor, SubjectID: city.ID}); err != nil {
		return err
	}
	player, _ := playerByIDValue(*trial.state, s.actor)
	if runtimeUnitDefinitionHasEffect(definition, EffectBuildingRemovesPopulation) {
		previous := city.Population
		if err = payNativeSettlerPopulation(city, trial.runtime.Constants.CityGrowthCoefficient); err != nil {
			return err
		}
		recordAICityPopulation(trial.state, *city, previous)
		if err = trial.adjustOrCollectMakePopCity(city.ID, previous); err != nil {
			return err
		}
	}
	if player.Controller == ControllerAI || city.NativeEconomy.TurnState.UseGovernor || len(city.Queue) > 1 || runtimeUnitDefinitionHasEffect(definition, EffectOnlyBuildOne) {
		city.Queue = append([]ProductionItem{}, city.Queue[1:]...)
	}
	// FinishBuildFront adds a SECOND real ZeroProduction event, even though the
	// shared stock write will be idempotent. Never deduplicate source chronology.
	b.ZeroSerials[1] = trial.state.NativeSourceTurn.Events.NextSerial
	b.Completed = true
	if err = trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventZeroProduction, Actor: s.actor, SubjectID: city.ID}); err != nil {
		return err
	}
	if err = trial.finishOwnedEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func nativeSourceZeroProductionInputs(state State, e NativeSourceEvent) error {
	if e.Kind != NativeSourceEventZeroProduction {
		return ErrNativeSourceFrameUnavailable
	}
	city, known := cityByID(state, e.SubjectID)
	if !known || city.OwnerID != e.Actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if b := city.NativeEconomy.TurnState.BuildingBuild; b != nil && b.Completed && !b.ZeroConsumed && e.Serial == b.ZeroSerial && e.PlayerRound == b.Producer.PlayerRound && e.Turn == b.Producer.FrameTurn {
		return nil
	}
	b := city.NativeEconomy.TurnState.UnitBuild
	if b == nil || !b.Completed || e.PlayerRound != b.Producer.PlayerRound || e.Turn != b.Producer.FrameTurn {
		return ErrNativeSourceFrameUnavailable
	}
	for n, serial := range b.ZeroSerials {
		if serial == e.Serial && b.ZerosConsumed&(1<<n) == 0 {
			return nil
		}
	}
	return ErrNativeSourceFrameUnavailable
}
func (s *nativeSourceResolutionSession) runNativeSourceZeroProduction() error {
	trial, check, err := s.closedRecordHandlerTrial(actorCities, s.cityRecordSet(), readSchedulerSlots)
	if err != nil {
		return err
	}
	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackZeroProduction); err != nil {
		return err
	}
	if err = nativeSourceZeroProductionInputs(*trial.state, e); err != nil {
		return err
	}
	city, _ := cityByID(*trial.state, e.SubjectID)
	city.StoredProduction = 0
	if b := city.NativeEconomy.TurnState.BuildingBuild; b != nil && b.ZeroSerial == e.Serial {
		b.ZeroConsumed = true
	} else {
		b := city.NativeEconomy.TurnState.UnitBuild
		for n, serial := range b.ZeroSerials {
			if serial == e.Serial {
				b.ZerosConsumed |= 1 << n
			}
		}
	}
	if err = enterNativeSourceCallback(trial.state, NativeSourceCallbackZeroProductionInterface); err != nil {
		return err
	}
	if err = trial.finishOwnedEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
