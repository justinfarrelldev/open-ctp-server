package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

func nativeSourceCreateBuildingInputs(state State, event NativeSourceEvent, runtime *rules.RuntimeRules) error {
	city, known := cityByID(state, event.SubjectID)
	if event.Kind != NativeSourceEventCreateBuilding || !known || city.OwnerID != event.Actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return ErrNativeSourceFrameUnavailable
	}
	b := city.NativeEconomy.TurnState.BuildingBuild
	if b == nil || b.Completed || b.CreateSerial != event.Serial || int(b.BuildingSourceIndex) != event.BuildingSourceIndex || b.Producer.Actor != event.Actor || b.Producer.PlayerRound != event.PlayerRound || b.Producer.FrameTurn != event.Turn {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceBuildingBuild(state, *city, runtime); err != nil {
		return err
	}
	return nativeSourceFundedBuildingInputs(state, event, runtime)
}

func (s *nativeSourceResolutionSession) runNativeSourceCreateBuilding() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackCreateBuilding); err != nil {
		return err
	}
	if err = nativeSourceCreateBuildingInputs(*trial.state, e, trial.runtime); err != nil {
		return err
	}
	city, _ := cityByID(*trial.state, e.SubjectID)
	b := city.NativeEconomy.TurnState.BuildingBuild
	item, err := canonicalProductionItem(trial.runtime, b.BuildingID)
	if err != nil {
		return err
	}
	// CityData::AddImprovement: source built bit, actual flag and recomputed
	// cached defense. RegisterCreateBuilding is source-empty (PlayerAI.cpp231).
	city.Buildings = append(city.Buildings, Building{ID: item.ID, Upkeep: item.Upkeep, ObsoletedBy: item.ObsoletedBy, Effects: item.Effects})
	city.NativeEconomy.TurnState.ImprovementBuilt = true
	city.NativeEconomy.TurnState.DefensiveBonus, err = nativeSourceCityDefensiveBonus(trial, city.ID)
	if err != nil {
		return err
	}
	// Unlike the unit POST callback, CreateBuilding calls FinishBuildFront in
	// PRIMARY. Buildings always remove their completed node, and produce ONE
	// actual AfterCurrent zero; no immediate stock subtraction/reset.
	city.Queue = append([]ProductionItem{}, city.Queue[1:]...)
	city.NativeEconomy.TurnState.SentInefficient = true
	b.Completed = true
	b.ZeroSerial = trial.state.NativeSourceTurn.Events.NextSerial
	if err = trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventZeroProduction, Actor: s.actor, SubjectID: city.ID}); err != nil {
		return err
	}
	// Events.cpp99/111 + GameEventHook.cpp22: later equal-priority
	// registration is inserted first. Gaia POST precedes Feat POST. The
	// duplicate identical FeatTracker registration is an excluded source bug.
	if err = enterNativeSourceCallback(trial.state, NativeSourceCallbackCreateBuildingGaia); err != nil {
		return err
	}
	if err = recordNativeGaiaBuildingChange(trial.state, city, b.BuildingID, 1, trial.runtime); err != nil {
		return err
	}
	if err = enterNativeSourceCallback(trial.state, NativeSourceCallbackCreateBuildingFeat); err != nil {
		return err
	}
	// Complete selected FindBuildingFeats data proves this actual no-op;
	// active feat targets were rejected before publication, not counted away.
	for _, id := range trial.runtime.NativeBuildingProduction.FeatBuildingIDs {
		if id == b.BuildingID {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
