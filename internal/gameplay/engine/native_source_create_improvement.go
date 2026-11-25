package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Work may change Gaia counters; require the actual construction history.
func nativeSourceCreateImprovementInputs(s State, actor string, r *rules.RuntimeRules) error {
	_, _, err := nativeSourceImprovementGaiaContext(&s, actor, r)
	if err != nil {
		return err
	}
	if !nativeSourceScriptsExcludeEvent(r, "CreateImprovement") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

func nativeSourceImprovementGaiaContext(s *State, actor string, r *rules.RuntimeRules) (*Nation, int32, error) {
	if !nativeTerrainWorkEnabled(r) || !nativeGaiaProfileEnabled(r) {
		return nil, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(s, nationForPlayer(*s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.OwnerID != actor || n.NativeEconomy.RulesHash != s.Rules.ContentHash ||
		n.NativeEconomy.TerrainWork == nil || n.NativeEconomy.Gaia == nil || validateNativeGaiaControllerState(n.NativeEconomy.Gaia) != nil {
		return nil, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, object := range r.NativeWorldUnion.Objects {
		if object.ID == "ENDGAME_PROCESSING_TOWER" && object.Gaia != nil {
			return n, object.Gaia.MinNeeded, nil
		}
	}
	return nil, 0, ErrNativeSourceTurnCallbacksUnavailable
}

func validateNativeSourceCreateImprovement(s State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	if !nativeTerrainWorkEnabled(r) || r.NativePublicWorks == nil || r.NativeCellObjectsVersion != rules.NativeCellObjectsVersion ||
		!physicalBodyToken(event.SubjectID) || event.Actor != s.NativeSourceTurn.Events.SelectedActor || event.Turn != s.Phase.Turn ||
		event.PlayerRound <= 0 || event.ImprovementSourceIndex < 1 || event.ImprovementSourceIndex > len(r.NativePublicWorks.Records) {
		return ErrNativeSourceFrameUnavailable
	}
	record := r.NativePublicWorks.Records[event.ImprovementSourceIndex-1]
	if nativeGaiaTowerID(r, record.ID) {
		player, known := playerByIDValue(s, event.Actor)
		if !known || player.Controller != ControllerAI || !nativeGaiaTowerWorkRecord(r, record) {
			return ErrNativeSourceFrameUnavailable
		}
	} else if !nativeSourceRoadPrioritiesDue(event.PlayerRound) || !nativePlainImprovementRecord(record) {
		return ErrNativeSourceFrameUnavailable
	}
	if _, exists := tileByID(s, event.SubjectID); !exists {
		return ErrNativeSourceFrameUnavailable
	}
	// Governor and tower placements are tails of this actor's actual BeginTurn
	// after WorldUnion and Roads, not generally admissible terrain commands.
	row := nativeDiplomaticParticipantFor(&s, event.Actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return ErrNativeSourceFrameUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != event.Turn || prior.PlayerRound != event.PlayerRound || prior.Actor != event.Actor || prior.EventSerial >= event.Serial ||
		s.NativeSourceTurn.Generation < prior.FrameGeneration || s.NativeSourceTurn.Generation-prior.FrameGeneration < 2 {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) runNativeSourceCreateImprovement() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackCreateImprovement)
	if err != nil {
		return err
	}
	event := *trial.state.NativeSourceTurn.Events.Current
	if event.Actor != ref.Actor || event.PlayerRound != ref.PlayerRound || event.SubjectID != ref.SubjectID {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativeSourceCreateImprovementInputs(*trial.state, event.Actor, trial.runtime); err != nil {
		return err
	}
	record := trial.runtime.NativePublicWorks.Records[event.ImprovementSourceIndex-1]
	if nativeGaiaTowerID(trial.runtime, record.ID) {
		err = trial.createNativeGaiaTower(event, record)
	} else {
		err = trial.createNativeGovernorImprovement(event)
	}
	if err != nil {
		return err
	}
	return s.publishNativeSourceImprovementTrial(trial, unchanged)
}

func (trial *nativeSourceResolutionSession) createNativeGovernorImprovement(event NativeSourceEvent) error {
	s, r := trial.state, trial.runtime
	tile, exists := tileByID(*s, event.SubjectID)
	if !exists || tile.OwnerID != event.Actor || !MovementSight(*s, event.Actor, false)[tile.ID] {
		return nil // A stale target is a rejected CreateImprovement, not a debit.
	}
	city, known := cityByID(*s, tile.InfluenceCityID)
	if !known || city.OwnerID != event.Actor {
		return nil
	}
	if city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return ErrNativeEconomyUnavailable
	}
	n := nationForID(s, nationForPlayer(*s, event.Actor))
	offer, allowed := nativeGovernorWorksOfferFor(r, event.ImprovementSourceIndex, tile.Terrain, n.Advances)
	if !allowed {
		return nil
	}
	budget, err := nativeGovernorWorksBudgetFor(*s, event.Actor, r)
	if err != nil {
		return err
	}
	if budget.maxEval == 0 || budget.materials-budget.reserve <= int64(offer.definition.PublicWorksCost) {
		return nil
	}
	records := nativeGovernorWorksRecords(r)
	var overlays []TileOverlay
	for _, overlay := range s.Overlays {
		if overlay.TileID == tile.ID {
			overlays = append(overlays, overlay)
		}
	}
	cell, err := nativeGovernorWorksCellAt(*s, r, tile, records, overlays)
	if err != nil {
		return err
	}
	_, cell.city = cityByTile(*s, tile.ID)
	player, _ := playerByIDValue(*s, event.Actor)
	cell.governed = nativeGovernorWorksEnabled(city, player)
	if !cell.allows(r, offer, records) {
		return nil
	}
	// The ordinary build body owns actual cost, pool allocation and debit. No
	// command/grant, supplied price, or new improvement instance is synthesized.
	if _, _, err := buildTerrainImprovement(s, event.Actor, BuildImprovementPayload{TileID: tile.ID, ImprovementID: offer.record.ID}, r); err != nil {
		return err
	}
	created := s.Overlays[len(s.Overlays)-1]
	if !nativeSourceSimpleWork(created, r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return InsertNativeCellTerrainImprovement(trial.ctx, s, r, tile.ID, created.ID)
}
